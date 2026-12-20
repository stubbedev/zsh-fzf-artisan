package engine

import (
	"fmt"
	"slices"

	"github.com/stubbedev/phpkit/token"
)

type Native uint8

const (
	NativeAuto Native = iota
	NativeAlways
	NativeNever
)

const (
	nativeOne   = "1"
	nativeYes   = "yes"
	nativeZero  = "0"
	nativeNo    = "no"
	nativeTrue  = token.TextTrue
	nativeFalse = token.TextFalse

	nativeAutoName   = "where only a completion closure can answer (default)"
	nativeAlwaysName = "always (" + EnvNative + ")"
	nativeNeverName  = "never (" + EnvNative + ")"

	errNative = "%s=%q is none of %q (always) or %q (never); completing live where only a completion closure can answer"
)

var (
	nativeNames = [...]string{NativeAuto: nativeAutoName, NativeAlways: nativeAlwaysName, NativeNever: nativeNeverName}
	nativeOn    = []string{nativeOne, nativeTrue, nativeYes}
	nativeOff   = []string{nativeZero, nativeFalse, nativeNo}
)

func (n Native) String() string { return nativeNames[n] }

func (n Native) allows(live bool) bool { return n == NativeAlways || n == NativeAuto && live }

func ParseNative(value string, set bool) (Native, error) {
	switch {
	case !set || value == token.TextNone:
		return NativeAuto, nil
	case slices.Contains(nativeOn, value):
		return NativeAlways, nil
	case slices.Contains(nativeOff, value):
		return NativeNever, nil
	}
	return NativeAuto, fmt.Errorf(errNative, EnvNative, value, nativeOn, nativeOff)
}
