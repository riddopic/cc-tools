package hooks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/riddopic/cc-tools/internal/hooks"
	"github.com/riddopic/cc-tools/internal/hooks/mocks"
)

func TestWithBackgroundPriority(t *testing.T) {
	errNotFound := errors.New("not found")

	tests := []struct {
		name       string
		goos       string
		env        string
		setupMocks func(*mocks.MockCommandRunner)
		wantName   string
		wantArgs   []string
	}{
		{
			name: "darwin uses taskpolicy utility clamp",
			goos: "darwin",
			env:  "",
			setupMocks: func(m *mocks.MockCommandRunner) {
				m.EXPECT().LookPath("taskpolicy").Return("/usr/sbin/taskpolicy", nil).Once()
			},
			wantName: "/usr/sbin/taskpolicy",
			wantArgs: []string{"-c", "utility", "make", "test"},
		},
		{
			name: "darwin falls back to nice without taskpolicy",
			goos: "darwin",
			env:  "",
			setupMocks: func(m *mocks.MockCommandRunner) {
				m.EXPECT().LookPath("taskpolicy").Return("", errNotFound).Once()
				m.EXPECT().LookPath("nice").Return("/usr/bin/nice", nil).Once()
			},
			wantName: "/usr/bin/nice",
			wantArgs: []string{"-n", "10", "make", "test"},
		},
		{
			name: "linux uses nice",
			goos: "linux",
			env:  "",
			setupMocks: func(m *mocks.MockCommandRunner) {
				m.EXPECT().LookPath("nice").Return("/usr/bin/nice", nil).Once()
			},
			wantName: "/usr/bin/nice",
			wantArgs: []string{"-n", "10", "make", "test"},
		},
		{
			name: "no priority tool runs command unchanged",
			goos: "linux",
			env:  "",
			setupMocks: func(m *mocks.MockCommandRunner) {
				m.EXPECT().LookPath("nice").Return("", errNotFound).Once()
			},
			wantName: "make",
			wantArgs: []string{"test"},
		},
		{
			name:       "opt-out env var runs command unchanged",
			goos:       "darwin",
			env:        "0",
			setupMocks: func(_ *mocks.MockCommandRunner) {},
			wantName:   "make",
			wantArgs:   []string{"test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inner := mocks.NewMockCommandRunner(t)
			tt.setupMocks(inner)
			// The generated mock records variadic args as a single []string.
			inner.On("RunContext", mock.Anything, "/proj", tt.wantName, tt.wantArgs).
				Return(&hooks.CommandOutput{Stdout: nil, Stderr: nil}, nil).Once()

			getenv := func(key string) string {
				if key == hooks.EnvValidateLowPriority {
					return tt.env
				}
				return ""
			}
			runner := hooks.WithBackgroundPriority(inner, getenv, tt.goos)

			_, err := runner.RunContext(context.Background(), "/proj", "make", "test")
			require.NoError(t, err)
		})
	}
}

func TestWithBackgroundPriority_DelegatesLookPath(t *testing.T) {
	inner := mocks.NewMockCommandRunner(t)
	inner.EXPECT().LookPath("nice").Return("/usr/bin/nice", nil).Once()
	inner.EXPECT().LookPath("make").Return("/usr/bin/make", nil).Once()

	runner := hooks.WithBackgroundPriority(inner, func(string) string { return "" }, "linux")

	path, err := runner.LookPath("make")
	require.NoError(t, err)
	assert.Equal(t, "/usr/bin/make", path)
}
