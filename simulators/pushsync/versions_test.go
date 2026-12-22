package pushsync

import "testing"

func TestRegisterTwice(t *testing.T) {
	const name = "registered by a test"
	t.Cleanup(func() { delete(versions, name) })

	Register(name, Version{})
	defer func() {
		if recover() == nil {
			t.Error("the second Register with one name does not panic")
		}
	}()
	Register(name, Version{})
}
