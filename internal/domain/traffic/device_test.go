package traffic

import (
	"math"
	"testing"
)

func TestDeviceFromWidth_Boundaries(t *testing.T) {
	cases := []struct {
		width float64
		want  Device
	}{
		{width: 0, want: DeviceUnknown},
		{width: 1, want: Mobile},
		{width: 575, want: Mobile},
		{width: 576, want: Tablet},
		{width: 991, want: Tablet},
		{width: 992, want: Laptop},
		{width: 1439, want: Laptop},
		{width: 1440, want: Desktop},
		{width: 100000, want: Desktop},
		{width: 100001, want: DeviceUnknown},
		{width: -1, want: DeviceUnknown},
	}
	for _, testCase := range cases {
		if got := DeviceFromWidth(testCase.width); got != testCase.want {
			t.Errorf("DeviceFromWidth(%v) = %q, want %q", testCase.width, got, testCase.want)
		}
	}
}

func TestDeviceFromWidth_NonInteger(t *testing.T) {
	for _, width := range []float64{375.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := DeviceFromWidth(width); got != DeviceUnknown {
			t.Errorf("DeviceFromWidth(%v) = %q, want Unknown", width, got)
		}
	}
}
