package werr_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gokern/werr/v2"
)

const topMsg = "top"

var errSentinel = errors.New("sentinel")

func wrapAt(err error, msg string) error { return werr.Wrapf(err, "%s", msg) }

func messages(err error) []string {
	var got []string

	werr.Walk(err, func(f werr.Frame) bool { //nolint:errcheck // only the frames matter
		got = append(got, f.Msg)

		return true
	})

	return got
}

func TestWalk_followsJoinIntoCause(t *testing.T) {
	t.Parallel()

	cause := wrapAt(wrapAt(io.EOF, "origin"), "mid")
	err := wrapAt(errors.Join(errSentinel, cause), topMsg)

	require.Equal(t, []string{topMsg, "mid", "origin"}, messages(err))

	var frames []string
	for f := range werr.Frames(err) {
		frames = append(frames, f.Msg)
	}

	require.Equal(t, []string{topMsg, "mid", "origin"}, frames)

	require.Same(t, io.EOF, werr.Walk(err, func(werr.Frame) bool { return true }))
	require.Len(t, werr.Callers(err), 3)
}

func TestWalk_firstPreOrderBranchOnly(t *testing.T) {
	t.Parallel()

	nested := errors.Join(errors.New("plain"), wrapAt(io.EOF, "first"))
	other := wrapAt(io.ErrUnexpectedEOF, "second")
	err := wrapAt(errors.Join(errSentinel, nested, other), topMsg)

	require.Equal(t, []string{topMsg, "first"}, messages(err))
}

func TestWalk_multiPercentW(t *testing.T) {
	t.Parallel()

	err := wrapAt(fmt.Errorf("%w: %w", errSentinel, wrapAt(io.EOF, "cause")), topMsg)

	require.Equal(t, []string{topMsg, "cause"}, messages(err))
}

func TestWalk_joinWithoutWerrKeepsJoinAsLeaf(t *testing.T) {
	t.Parallel()

	joined := errors.Join(errSentinel, io.EOF)
	err := wrapAt(joined, topMsg)

	require.Same(t, joined, werr.Walk(err, func(werr.Frame) bool { return true }))
	require.Len(t, werr.Callers(err), 1)
}

func TestWalk_doesNotCrossSingleUnwrapWrapperInsideJoin(t *testing.T) {
	t.Parallel()

	hidden := fmt.Errorf("ctx: %w", wrapAt(io.EOF, "hidden"))
	err := wrapAt(errors.Join(errSentinel, hidden), topMsg)

	require.Equal(t, []string{topMsg}, messages(err))
}

func TestWalk_skipsTypedNilBranch(t *testing.T) {
	t.Parallel()

	var typedNil *werr.Error

	err := wrapAt(errors.Join(typedNil, nil, wrapAt(io.EOF, "real")), topMsg)

	require.Equal(t, []string{topMsg, "real"}, messages(err))
	require.Len(t, werr.Callers(err), 2)
}

func TestWalk_earlyStopAfterJoinFrame(t *testing.T) {
	t.Parallel()

	err := wrapAt(errors.Join(errSentinel, wrapAt(io.EOF, "cause")), topMsg)

	calls := 0
	rest := werr.Walk(err, func(werr.Frame) bool {
		calls++

		return calls < 2
	})

	require.Equal(t, 2, calls)
	require.Same(t, io.EOF, werr.StripAll(rest))
}

func TestWalk_headJoinNotFollowed(t *testing.T) {
	t.Parallel()

	err := errors.Join(errSentinel, wrapAt(io.EOF, "cause"))

	require.Nil(t, werr.Callers(err))
	require.Empty(t, messages(err))
}

func TestWalk_deepJoinNestingIsCutOff(t *testing.T) {
	t.Parallel()

	err := wrapAt(io.EOF, "buried")
	for range 200 {
		err = errors.Join(err)
	}

	err = wrapAt(err, topMsg)

	require.NotPanics(t, func() {
		require.Equal(t, []string{topMsg}, messages(err))
	})
}

func TestEveryLeaf(t *testing.T) {
	t.Parallel()

	isEOF := func(leaf error) bool { return leaf == io.EOF } //nolint:errorlint // exact leaf identity is the point

	var typedNil *werr.Error

	tests := map[string]struct {
		err  error
		ok   func(error) bool
		want bool
	}{
		"nil":                {nil, func(error) bool { return true }, false},
		"single leaf":        {io.EOF, isEOF, true},
		"single leaf reject": {io.ErrClosedPipe, isEOF, false},
		"through werr":       {wrapAt(wrapAt(io.EOF, "a"), "b"), isEOF, true},
		"through fmt":        {fmt.Errorf("x: %w", io.EOF), isEOF, true},
		"join all match":     {werr.Wrap(errors.Join(io.EOF, wrapAt(io.EOF, "c"))), isEOF, true},
		"join one rejects":   {werr.Wrap(errors.Join(io.EOF, errSentinel)), isEOF, false},
		"nil branches":       {errors.Join(nil, io.EOF, nil), isEOF, true},
		"typed nil leaf": {
			errors.Join(io.EOF, typedNil),
			func(error) bool { return true },
			false,
		},
		"join inside join": {errors.Join(errors.Join(io.EOF, io.EOF), io.EOF), isEOF, true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, werr.EveryLeaf(tc.err, tc.ok))
		})
	}
}

func TestEveryLeaf_shortCircuitsAndPreOrder(t *testing.T) {
	t.Parallel()

	err := errors.Join(errSentinel, io.EOF, io.ErrClosedPipe)

	var seen []error

	got := werr.EveryLeaf(err, func(leaf error) bool {
		seen = append(seen, leaf)

		return leaf == errSentinel //nolint:errorlint // identity
	})

	require.False(t, got)
	require.Equal(t, []error{errSentinel, io.EOF}, seen)
}

func TestEveryLeaf_emptyMultiErrorErrorIsALeaf(t *testing.T) {
	t.Parallel()

	empty := emptyMultiError{}

	require.False(t, werr.EveryLeaf(empty, func(error) bool { return false }))
	require.True(t, werr.EveryLeaf(empty, func(leaf error) bool { return errors.Is(leaf, empty) }))
}

type emptyMultiError struct{}

func (emptyMultiError) Error() string   { return "empty" }
func (emptyMultiError) Unwrap() []error { return []error{nil} }

func TestEveryLeaf_failsClosedOnDepthAndCycles(t *testing.T) {
	t.Parallel()

	err := io.EOF
	for range 200 {
		err = werr.Wrap(err)
	}

	called := false

	require.False(t, werr.EveryLeaf(err, func(error) bool {
		called = true

		return true
	}))
	require.False(t, called, "ok must not be called for an unreached leaf")

	cyc := &cycle{}
	cyc.next = []error{cyc}

	require.NotPanics(t, func() {
		require.False(t, werr.EveryLeaf(cyc, func(error) bool { return true }))
	})
}

type cycle struct{ next []error }

func (*cycle) Error() string     { return "cycle" }
func (c *cycle) Unwrap() []error { return c.next }

func TestWalk_wideSharedTreeIsBounded(t *testing.T) {
	t.Parallel()

	// Each level holds the previous one twice, so the paths double per level
	// while the tree stays shallow. Without a node cap this is 2^60 visits.
	shared := errSentinel
	for range 60 {
		shared = errors.Join(shared, shared)
	}

	err := wrapAt(shared, topMsg)

	require.Equal(t, []string{topMsg}, messages(err))
	require.False(t, werr.EveryLeaf(err, func(error) bool { return true }))
}
