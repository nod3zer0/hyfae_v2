package relay

import (
	"reflect"
	"testing"
)

func TestPinsChangedListenersFireInRegistrationOrder(t *testing.T) {
	for round := 0; round < 100; round++ {
		r := &Relay{}
		var got []int
		var want []int
		for i := 0; i < 8; i++ {
			id := i
			r.OnPinsChanged(func() { got = append(got, id) })
			want = append(want, i)
		}

		r.firePinsChanged()

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("listener order = %v, want registration order %v", got, want)
		}
	}
}
