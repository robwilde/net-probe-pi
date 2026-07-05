package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// subcommand looks up a direct child of root by name.
func subcommand(root *cobra.Command, name string) *cobra.Command {
	for _, c := range root.Commands() {
		if c.Name() == name {
			return c
		}
	}
	return nil
}

func TestRootCommandWiring(t *testing.T) {
	root := newRootCmd()

	assert.Equal(t, "netprobe", root.Name())

	for _, name := range []string{"run", "diagnostics", "migrate", "version"} {
		assert.NotNilf(t, subcommand(root, name), "expected subcommand %q to be wired", name)
	}
}

func TestVersionCommandPrintsVersion(t *testing.T) {
	root := newRootCmd()

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"version"})

	require.NoError(t, root.Execute())
	assert.Equal(t, version, strings.TrimSpace(out.String()))
}

func TestRunCommandGreetsOnConsole(t *testing.T) {
	root := newRootCmd()

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"run"})

	require.NoError(t, root.Execute())
	assert.Contains(t, out.String(), "Hello from NetProbe")
}
