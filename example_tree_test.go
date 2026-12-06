package werr_test

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/gokern/werr/v2"
)

// A classification sentinel joined with its cause keeps the wrap sites of
// the cause: Walk continues into the first joined branch that holds a
// werr.Error.
func ExampleWalk_join() {
	errNotFound := errors.New("not found")

	read := func() error { return werr.Wrapf(io.ErrUnexpectedEOF, "read row") }
	err := werr.Wrapf(errors.Join(errNotFound, read()), "load user")

	for f := range werr.Frames(err) {
		fmt.Println(f.Msg)
	}

	fmt.Println(errors.Is(err, errNotFound))

	// Output:
	// load user
	// read row
	// true
}

// EveryLeaf answers "is this error made of nothing but X" over the whole
// tree, however it was joined and wrapped.
func ExampleEveryLeaf() {
	canceled := func(leaf error) bool { return errors.Is(leaf, context.Canceled) }

	onlyCancel := werr.Wrap(errors.Join(context.Canceled, werr.Wrap(context.Canceled)))
	mixed := werr.Wrap(errors.Join(context.Canceled, io.EOF))

	fmt.Println(werr.EveryLeaf(onlyCancel, canceled))
	fmt.Println(werr.EveryLeaf(mixed, canceled))
	fmt.Println(werr.EveryLeaf(nil, canceled))

	// Output:
	// true
	// false
	// false
}
