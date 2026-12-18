package tools

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultRegistry(t *testing.T) {
	reg := CreateDefaultRegistry()

	defs := reg.Definitions()
	require.Len(t, defs, 2)
	assert.Equal(t, "current_time", defs[0].Name)
	assert.Equal(t, "host_info", defs[1].Name)

	timeOut, err := reg.Execute(context.Background(), "current_time", nil)
	require.NoError(t, err)
	assert.Contains(t, timeOut, "utc=")

	hostOut, err := reg.Execute(context.Background(), "host_info", nil)
	require.NoError(t, err)
	assert.Contains(t, hostOut, "os=")

	_, err = reg.Execute(context.Background(), "missing_tool", nil)
	assert.Error(t, err)
}
