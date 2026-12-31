export const base = "/s3"; // as in urls.go

// The folder shown in #content ("" is the bucket root).
export const currentPrefix = () => document.querySelector("#content .crumbs")?.dataset.prefix ?? "";
