package runner

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostAgentConfig is the largest configuration of the agent's repository the runner reads.
const mostAgentConfig = 1 << 20

// withLineEndings is env staging line endings as the agent's git does, by the core.autocrlf its repository's configuration sets
// or, failing that, the home's or the system's: Git for Windows sets it, and a folder checked out with CRLF that the runner staged
// as it is would differ from the agent's commits on every line, and a pull would not merge into it. Nothing else of the agent's
// configuration is read, and no file a configuration includes. The home is the agent's, so its files are read as the agent's
// repository is, never waited on.
func withLineEndings(ctx context.Context, dir task.Dir, env []string) []string {
	value := agentAutocrlf(ctx, dir)
	for _, file := range homeConfigs() {
		if value != "" {
			break
		}
		if text, ok := readPlainFile(file, mostAgentConfig); ok {
			value = configured(ctx, withVars(os.Environ(), noConfig()...), text, "--file", "-")
		}
	}
	if value == "" {
		value = configured(ctx, withVars(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_DIR="+objectsOf(dir)), nil, "--system")
	}
	if value == "" {
		return env
	}
	return withVars(env, "GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_2=core.autocrlf", "GIT_CONFIG_VALUE_2="+value)
}

// agentAutocrlf is the core.autocrlf the agent's repository's own configuration sets, or nothing.
func agentAutocrlf(ctx context.Context, dir task.Dir) string {
	text, ok := agentConfigText(dir)
	if !ok {
		return ""
	}
	return configured(ctx, withVars(os.Environ(), noConfig()...), text, "--file", "-")
}

// homeConfigs is the home's git configuration files, the one git lets win first: ~/.gitconfig, then git/config under
// XDG_CONFIG_HOME or ~/.config.
func homeConfigs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	return []string{filepath.Join(home, ".gitconfig"), filepath.Join(xdg, "git", "config")}
}

// readPlainFile is a file's contents when it is a plain file of at most most bytes. It is opened so that a FIFO does not hold it.
func readPlainFile(name string, most int64) ([]byte, bool) {
	file, err := os.OpenFile(name, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > most {
		return nil, false
	}
	text, err := io.ReadAll(io.LimitReader(file, most))
	return text, err == nil
}

// agentConfig is the value the agent's repository's own configuration gives key, lower-cased, or nothing. No include is followed.
func agentConfig(ctx context.Context, dir task.Dir, key string) string {
	text, ok := agentConfigText(dir)
	if !ok {
		return ""
	}
	output, err := gitOut(ctx, withVars(os.Environ(), noConfig()...), bytes.NewReader(text), "config", "--no-includes", "--file", "-",
		"--get", key)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(output)))
}

// agentConfigText is the agent's repository's own configuration, up to mostAgentConfig bytes of it.
func agentConfigText(dir task.Dir) ([]byte, bool) {
	repo, ok := openAgentRepo(workingFolderOf(dir))
	if !ok {
		return nil, false
	}
	defer repo.close()
	return repo.readPlain("config", mostAgentConfig)
}

// configured is the core.autocrlf git reads, from the configuration given or the one env names, when it is one git knows.
func configured(ctx context.Context, env []string, config []byte, from ...string) string {
	// No include is followed: one can name a pipe, which git would wait on.
	args := append(append([]string{"config", "--no-includes"}, from...), "--type=bool-or-str", "--get", "core.autocrlf")
	output, err := gitOut(ctx, env, bytes.NewReader(config), args...)
	if err != nil {
		return ""
	}
	switch value := strings.ToLower(strings.TrimSpace(string(output))); value {
	case "true", "false", "input":
		return value
	}
	return ""
}
