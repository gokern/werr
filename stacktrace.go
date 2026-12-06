package werr

// Callers returns the wrap-site PCs from err's chain in innermost-first
// order: index 0 is closest to the leaf, the last entry is the outermost
// wrap. The order matches runtime.Callers, so the result feeds straight
// into runtime.CallersFrames or any APM SDK that consumes []uintptr
// (Sentry, OpenTelemetry, Datadog).
//
// Like [Walk], iteration stops at the first link that holds no werr.Error,
// so chains that cross fmt.Errorf("%w", werrErr) lose everything past the
// boundary. A multi-error link (errors.Join, fmt.Errorf with several %w)
// below a werr frame is followed into its first branch, in pre-order, that
// holds a *werr.Error; the other branches contribute no frames. A
// multi-error at the head of err is not followed.
// Frames with pc == 0 are dropped, not zero-padded.
//
// Callers reports only what werr captured itself. A recovered panic carries a
// complete goroutine stack down to runtime.goexit, and the wrap sites are
// frames from that same stack, so splicing the two would place code outside
// goexit. Use panics.As(err).StackTrace() for the panic's own stack.
//
// Returns nil if err is nil or its outermost link is not a *Error.
// Allocates one slice, sized to the surviving frames.
//
// A typed-nil *Error at the head or as the direct link under a frame ends
// the walk: we break before dereferencing. Inside a multi-error a typed-nil
// branch is skipped and the search continues with the next one. Real wrap
// chains never produce typed-nil links, but reflection callers like
// sentry-go can hand us a typed-nil receiver, and the same check covers it.
func Callers(err error) []uintptr {
	// Two-pass on purpose: count first to size the slice exactly, then
	// fill from the tail so outermost-first chain order flips into
	// innermost-first output. We tried single-pass + inline buffer +
	// reverse-copy; it benched ~5% slower because append's cap-check
	// inside the chain walk costs more than the direct indexed writes
	// used here, and arena locality means the "second traversal is
	// expensive" argument doesn't actually apply.
	n := 0

	we, _ := err.(*Error) //nolint:errorlint
	for ; we != nil; we = nextWrap(we.err) {
		if we.pc != 0 {
			n++
		}
	}

	if n == 0 {
		return nil
	}

	pcs := make([]uintptr, n)
	i := n - 1

	we, _ = err.(*Error) //nolint:errorlint
	for ; we != nil; we = nextWrap(we.err) {
		if we.pc != 0 && i >= 0 {
			pcs[i] = we.pc
			i--
		}
	}

	return pcs
}
