package werr

// maxDepth bounds every descent into a multi-error tree: the search for a
// werr.Error below a join in [Walk], [Frames] and [Callers], and the leaf
// check in [EveryLeaf]. A tree deeper than this, or one that cycles, is cut
// off instead of recursing without end.
const maxDepth = 64

// maxNodes bounds how many errors one search or leaf check visits, so a
// shared-branch tree whose paths multiply cannot run for ever within
// maxDepth.
const maxNodes = 4096

// multiUnwrapper is the interface of errors.Join and of fmt.Errorf with
// several %w verbs.
type multiUnwrapper interface{ Unwrap() []error }

// nextWrap returns the *Error a frame walk continues with, given the error
// directly under the previous frame. That is err itself when it is a
// non-nil *Error, otherwise the first *Error found in pre-order through
// multi-error links. It returns nil when the walk ends here.
func nextWrap(err error) *Error {
	if we, ok := err.(*Error); ok { //nolint:errorlint
		return we
	}

	budget := maxNodes

	return firstBranchWrap(err, 0, &budget)
}

func firstBranchWrap(err error, depth int, budget *int) *Error {
	multi, ok := err.(multiUnwrapper)
	if !ok || depth >= maxDepth {
		return nil
	}

	for _, child := range multi.Unwrap() {
		*budget--
		if *budget < 0 {
			return nil
		}

		if we, isWrap := child.(*Error); isWrap { //nolint:errorlint
			if we != nil {
				return we
			}

			continue
		}

		we := firstBranchWrap(child, depth+1, budget)
		if we != nil {
			return we
		}
	}

	return nil
}

// EveryLeaf reports whether err is non-nil and every leaf of its error tree
// satisfies ok. A leaf is an error with no children: Unwrap() error
// returning nil, no Unwrap method, or Unwrap() []error with no non-nil
// element. Nil branches of a multi-error are skipped. [Error] layers,
// fmt.Errorf("%w") wrappers and errors.Join nodes are not leaves; the check
// descends through them.
//
// EveryLeaf fails closed: it returns false for a nil err and for a typed-nil
// *Error anywhere in the tree, and for a tree deeper than 64 levels or with
// more than 4096 nodes it returns false without calling ok on the part it
// did not reach. ok is called at most once per leaf, in
// pre-order, and not after it has returned false.
//
// Use it to classify an error by what it ultimately consists of:
//
//	onlyCancel := werr.EveryLeaf(err, func(leaf error) bool {
//	    return errors.Is(leaf, context.Canceled)
//	})
func EveryLeaf(err error, ok func(leaf error) bool) bool {
	budget := maxNodes

	return err != nil && everyLeaf(err, ok, 0, &budget)
}

func everyLeaf(err error, accept func(error) bool, depth int, budget *int) bool {
	*budget--
	if depth >= maxDepth || *budget < 0 {
		return false
	}

	typed, isWrap := err.(*Error) //nolint:errorlint
	if isWrap && typed == nil {
		return false
	}

	many, one := children(err)
	if one != nil {
		return everyLeaf(one, accept, depth+1, budget)
	}

	count := 0

	for _, child := range many {
		if child == nil {
			continue
		}

		count++

		if !everyLeaf(child, accept, depth+1, budget) {
			return false
		}
	}

	if count == 0 {
		return accept(err)
	}

	return true
}

// children returns the single wrapped error or the branches of a
// multi-error; both are empty for a leaf.
func children(err error) ([]error, error) {
	switch node := err.(type) { //nolint:errorlint
	case *Error:
		if node == nil {
			return nil, nil
		}

		return nil, node.err
	case multiUnwrapper:
		return node.Unwrap(), nil
	case interface{ Unwrap() error }:
		return nil, node.Unwrap() //nolint:wrapcheck // inspects the tree; nothing is returned to a caller as a failure.
	default:
		return nil, nil
	}
}
