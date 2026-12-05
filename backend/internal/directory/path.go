package directory

import (
	"strings"

	"github.com/google/uuid"
)

// A materialized path names an object by the ids from the root folder down to it, each followed
// by a slash: "/<root-id>/…/<own-id>/". A folder's path ends with its own id; a user's, group's or
// client's with its own id after its folder's path (LeafPath). This file is the one place that
// builds and takes apart that format.

// pathSegment is the length of one segment of a materialized path: a UUID and its slash.
const pathSegment = 36 + 1

// LeafPath is the path of the object with id in the folder at folderPath: a user, group or client
// there, or a subfolder of it.
func LeafPath(folderPath string, id uuid.UUID) string { return folderPath + id.String() + "/" }

// Ancestors returns the paths of the folders above the object at path, root first: "/R/S/E/A/"
// gives "/R/", "/R/S/", "/R/S/E/". The root's path has none.
func Ancestors(path string) []string {
	var out []string
	for i := 1; i < len(path)-1; i++ {
		if path[i] == '/' {
			out = append(out, path[:i+1])
		}
	}
	return out
}

// PathIDs parses a materialized path into its ids, root first. A segment that is not a UUID
// (a corrupt path) is an error, so a non-nil result is never empty.
func PathIDs(path string) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		id, err := uuid.Parse(seg)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}
