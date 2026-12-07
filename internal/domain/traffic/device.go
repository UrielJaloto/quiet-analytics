package traffic

import "math"

const (
	DeviceUnknown = "Unknown"
	Mobile        = "Mobile"
	Tablet        = "Tablet"
	Laptop        = "Laptop"
	Desktop       = "Desktop"
)

const (
	MaximumScreenWidth = 100000
	minimumTabletWidth = 576
	minimumLaptopWidth = 992
	minimumDesktop     = 1440
)

func DeviceFromWidth(weight float64) string {
	if !isScreenWidth(weight) {
		return DeviceUnknown
	}
	switch {
	case weight >= minimumDesktop:
		return Desktop
	case weight >= minimumLaptopWidth:
		return Laptop
	case weight >= minimumTabletWidth:
		return Tablet
	}
	return Mobile
}

func isScreenWidth(weight float64) bool {
	isWhole := !math.IsNaN(weight) && !math.IsInf(weight, 0) && weight == math.Trunc(weight)
	return isWhole && weight >= 1 && weight <= MaximumScreenWidth
}
