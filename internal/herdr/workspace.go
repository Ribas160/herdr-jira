package herdr

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	socketExt          = ".sock"
	safeStemPrefix     = "ws-"
	hashedStemPrefix   = "wh-"
	hashedStemByteSize = 8
)

var safeWorkspaceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

type Target struct {
	Workspace string
	Socket    string
}

func NewTarget(stateDir, workspace string) Target {
	workspace = strings.TrimSpace(workspace)

	return Target{Workspace: workspace, Socket: SocketPath(stateDir, workspace)}
}

func SocketPath(dir, workspace string) string {
	return filepath.Join(dir, socketStem(strings.TrimSpace(workspace))+socketExt)
}

// socketStem hashes ids that are long or carry other characters, so every socket path stays short
// (macOS allows 104 bytes) and two different ids never share a socket.
func socketStem(workspace string) string {
	if workspace == "" {
		return PluginID
	}

	if safeWorkspaceID.MatchString(workspace) {
		return safeStemPrefix + workspace
	}

	sum := sha256.Sum256([]byte(workspace))

	return hashedStemPrefix + hex.EncodeToString(sum[:hashedStemByteSize])
}

func PaneWorkspace(paneID string) string {
	workspace, _, found := strings.Cut(strings.TrimSpace(paneID), ":")

	if !found {
		return ""
	}

	return workspace
}
