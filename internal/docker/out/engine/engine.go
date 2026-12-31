// Package engine talks to the local Docker through its HTTP API on a Unix socket.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Highest Docker Engine API 1.x minor version supported by this client.
const maxAPIMinor = 57

// ErrUnreachable: nothing answers on the socket, usually because Colima is stopped.
var ErrUnreachable = errors.New("cannot reach Docker")

// Error is a refusal by Docker, e.g. because something is still in use.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return "Docker: " + e.Message }

type Container struct {
	ID      string
	Names   []string // each with a leading "/"
	Image   string
	ImageID string
	Created int64
	State   string // running, exited, created, paused, restarting, removing, dead
	Status  string // e.g. "Up 2 hours"
	Labels  map[string]string
	Ports   []Port
	Mounts  []Mount
}

type Port struct {
	IP          string
	PrivatePort int
	PublicPort  int // 0: not published
	Type        string
}

type Mount struct {
	Type string // "volume", "bind", ...
	Name string // of the volume
}

type Image struct {
	ID         string `json:"Id"`
	RepoTags   []string
	Created    int64
	Size       int64
	SharedSize int64 // part of Size that other images use too; -1 when not calculated
}

type Volume struct {
	Name      string
	CreatedAt time.Time
	Labels    map[string]string
}

// Usage holds the sizes that Docker has to add up from the file system.
type Usage struct {
	Containers map[string]int64 // container ID -> size of its own files
	Volumes    map[string]int64 // volume name -> size
	BuildCache int64            // what clearing the build cache frees
}

type Client struct {
	http  *http.Client
	minor atomic.Int32 // zero until Docker answers a ping
}

func New(socket string) *Client {
	return &Client{http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
			if err != nil && ctx.Err() == nil {
				return nil, fmt.Errorf("%w (%w)", ErrUnreachable, err)
			}

			return conn, err
		},
	}}}
}

// Ping refreshes the negotiated version, including after a Colima restart.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.negotiate(ctx)
	return err
}

func (c *Client) negotiate(ctx context.Context) (int32, error) {
	res, err := c.send(ctx, http.MethodHead, "/_ping", nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()

	version := res.Header.Get("API-Version")
	raw, ok := strings.CutPrefix(version, "1.")
	minor, err := strconv.ParseUint(raw, 10, 32)
	if !ok || err != nil || minor == 0 {
		c.minor.Store(0)
		return 0, fmt.Errorf("invalid Docker API version %q", version)
	}
	selected := int32(min(minor, maxAPIMinor))
	c.minor.Store(selected)
	return selected, nil
}

// Negotiate lazily because Docker may be stopped when the app starts.
func (c *Client) do(ctx context.Context, method, path string, query url.Values) (*http.Response, error) {
	minor := c.minor.Load()
	if minor == 0 {
		var err error
		minor, err = c.negotiate(ctx)
		if err != nil {
			return nil, err
		}
	}
	return c.send(ctx, method, fmt.Sprintf("/v1.%d%s", minor, path), query)
}

// send uses the Unix socket configured in New. The caller closes successful responses.
func (c *Client) send(ctx context.Context, method, path string, query url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return nil, err
	}

	req.URL.RawQuery = query.Encode()
	res, err := c.http.Do(req)
	if err != nil {
		// Colima may still forward the socket while Docker is down.
		if errors.Is(err, io.EOF) {
			err = fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		if errors.Is(err, ErrUnreachable) {
			c.minor.Store(0)
		}

		return nil, fmt.Errorf("ask Docker: %w", err)
	}

	if res.StatusCode < 400 {
		return res, nil
	}
	defer func() { _ = res.Body.Close() }()

	var body struct{ Message string }
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body); err != nil || body.Message == "" {
		body.Message = res.Status
	}

	return nil, fmt.Errorf("%s %s: %w", method, path, &Error{Status: res.StatusCode, Message: body.Message})
}

func (c *Client) get(ctx context.Context, path string, query url.Values, into any) error {
	res, err := c.do(ctx, http.MethodGet, path, query)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	if err = json.NewDecoder(res.Body).Decode(into); err != nil {
		return fmt.Errorf("read Docker's answer to %s: %w", path, err)
	}

	return nil
}

func (c *Client) change(ctx context.Context, method, path string, query url.Values) error {
	res, err := c.do(ctx, method, path, query)
	if err != nil {
		return err
	}

	_, _ = io.Copy(io.Discard, res.Body) // some calls work until the body is read

	return res.Body.Close()
}

type Version struct {
	Version       string
	APIVersion    string `json:"ApiVersion"`
	MinAPIVersion string
	OS            string
	Arch          string
	APIInUse      string `json:"-"`
}

func (c *Client) Version(ctx context.Context) (Version, error) {
	var v Version
	if err := c.get(ctx, "/version", nil, &v); err != nil {
		return Version{}, err
	}
	if minor := c.minor.Load(); minor != 0 {
		v.APIInUse = fmt.Sprintf("1.%d", minor)
	}
	return v, nil
}

// Containers lists all containers, running or not.
func (c *Client) Containers(ctx context.Context) ([]Container, error) {
	var list []Container

	return list, c.get(ctx, "/containers/json", url.Values{"all": {"1"}}, &list)
}

func (c *Client) Images(ctx context.Context) ([]Image, error) {
	var list []Image

	return list, c.get(ctx, "/images/json", url.Values{"shared-size": {"1"}}, &list)
}

func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	var body struct{ Volumes []Volume }

	err := c.get(ctx, "/volumes", nil, &body)

	return body.Volumes, err
}

// Usage adds up sizes, which can take long with much data.
func (c *Client) Usage(ctx context.Context) (Usage, error) {
	type container struct {
		ID     string `json:"Id"`
		SizeRw int64
	}
	type volume struct {
		Name      string
		UsageData *struct{ Size int64 }
	}
	type cache struct {
		Size          int64
		InUse, Shared bool
	}
	var body struct {
		ContainerUsage  *struct{ Items []container }
		VolumeUsage     *struct{ Items []volume }
		BuildCacheUsage *struct{ Items []cache }

		// Engines before 1.52 return the detailed lists directly.
		Containers []container
		Volumes    []volume
		BuildCache []cache
	}
	query := url.Values{"type": {"container", "volume", "build-cache"}, "verbose": {"1"}}
	if err := c.get(ctx, "/system/df", query, &body); err != nil {
		return Usage{}, err
	}

	if body.ContainerUsage != nil && body.VolumeUsage != nil && body.BuildCacheUsage != nil {
		body.Containers = body.ContainerUsage.Items
		body.Volumes = body.VolumeUsage.Items
		body.BuildCache = body.BuildCacheUsage.Items
	} else if body.Containers == nil && body.Volumes == nil && body.BuildCache == nil {
		return Usage{}, errors.New("missing Docker disk usage details")
	}

	usage := Usage{Containers: map[string]int64{}, Volumes: map[string]int64{}}

	for _, item := range body.Containers {
		usage.Containers[item.ID] = item.SizeRw
	}

	for _, item := range body.Volumes {
		if item.UsageData != nil && item.UsageData.Size >= 0 {
			usage.Volumes[item.Name] = item.UsageData.Size
		}
	}

	for _, item := range body.BuildCache {
		if !item.InUse && !item.Shared {
			usage.BuildCache += item.Size
		}
	}

	return usage, nil
}

// Start, Stop and Restart return once Docker is done. Stopping gives the container ten seconds to
// finish by itself.
func (c *Client) Start(ctx context.Context, id string) error {
	return c.change(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil)
}

func (c *Client) Stop(ctx context.Context, id string) error {
	return c.change(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/stop", nil)
}

func (c *Client) Restart(ctx context.Context, id string) error {
	return c.change(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/restart", nil)
}

// RemoveContainer removes a stopped container. Its volumes stay.
func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	return c.change(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id), nil)
}

// RemoveImage removes the tag ref, or the image with that ID. Removing the last tag removes the image.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	return c.change(ctx, http.MethodDelete, "/images/"+url.PathEscape(ref), nil)
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return c.change(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name), nil)
}

// ClearBuildCache removes the whole unused build cache and returns how much that freed.
func (c *Client) ClearBuildCache(ctx context.Context) (int64, error) {
	res, err := c.do(ctx, http.MethodPost, "/build/prune", url.Values{"all": {"1"}})
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()

	var body struct{ SpaceReclaimed int64 }
	if err = json.NewDecoder(res.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("read Docker's answer: %w", err)
	}

	return body.SpaceReclaimed, nil
}

// Logs returns the last lines of the container's output, standard output and error mixed as they came.
// Of very long lines it returns the last maxLogBytes.
func (c *Client) Logs(ctx context.Context, id string, lines int) (string, error) {
	var details struct{ Config struct{ Tty bool } }
	if err := c.get(ctx, "/containers/"+url.PathEscape(id)+"/json", nil, &details); err != nil {
		return "", err
	}

	res, err := c.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/logs",
		url.Values{"stdout": {"1"}, "stderr": {"1"}, "tail": {strconv.Itoa(lines)}})
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()

	var out tail

	if details.Config.Tty { // a terminal has a single stream, sent as it is
		_, err = io.Copy(&out, res.Body)
	} else {
		err = joinStreams(&out, res.Body)
	}

	if err != nil {
		return "", fmt.Errorf("read logs: %w", err)
	}

	return out.String(), nil
}

const maxLogBytes = 4 << 20

// tail keeps the last maxLogBytes written to it.
type tail struct{ data []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	if len(t.data) > 2*maxLogBytes { // not on every write, since it copies
		t.data = append(t.data[:0], t.data[len(t.data)-maxLogBytes:]...)
	}

	return len(p), nil
}

func (t *tail) String() string { return string(t.data[max(0, len(t.data)-maxLogBytes):]) }

// joinStreams strips the headers Docker puts before each piece of output: one byte for the stream,
// three empty ones, and the length in four.
func joinStreams(out io.Writer, in io.Reader) error {
	var header [8]byte

	for {
		if _, err := io.ReadFull(in, header[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) { // the end
				return nil
			}

			return err
		}

		size := int64(header[4])<<24 | int64(header[5])<<16 | int64(header[6])<<8 | int64(header[7])
		if _, err := io.CopyN(out, in, size); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return err
		}
	}
}
