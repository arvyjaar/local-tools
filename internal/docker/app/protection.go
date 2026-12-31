package app

// RemovalBlock is empty when the current snapshot permits removal.
type RemovalBlock string

const (
	BlockRunning RemovalBlock = "running"
	BlockInUse   RemovalBlock = "in_use"
	BlockCluster RemovalBlock = "cluster"
)

func containerBlock(c Container) RemovalBlock {
	if c.Cluster != "" {
		return BlockCluster
	}
	if c.Active() {
		return BlockRunning
	}
	return ""
}

func resourceBlock(cluster string, users []string) RemovalBlock {
	if cluster != "" {
		return BlockCluster
	}
	if len(users) > 0 {
		return BlockInUse
	}
	return ""
}

// RemovalDenied carries the same reason and evidence used in inventory results.
type RemovalDenied struct {
	Name    string
	Reason  RemovalBlock
	Cluster string
	UsedBy  []string
}

func (e RemovalDenied) Error() string { return "removal denied: " + string(e.Reason) }
