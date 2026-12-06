package cluster

import "math"

// todo: find out what this actually means

// Projector maps lon/lat to metres with a Transverse Mercator projection on
// the WGS84 ellipsoid, centred on the region: the same projection as UTM,
// but with its own central meridian and a scale of 1, so distances near the
// centre are true ground distances. Within 100 km of the centre, distances
// are off by less than 0.02%.
//
// The maths is Karney's 6th-order Krüger series ("Transverse Mercator with
// an accuracy of a few nanometers", J. Geodesy 85, 2011), as used by PROJ.
// project_test.go checks it against PROJ.
type Projector struct {
	lon0 float64 // central meridian, radians
	y0   float64 // northing of the origin latitude, so the centre is (0, 0)
}

// WGS84 ellipsoid.
const (
	semiMajor  = 6378137.0
	flattening = 1 / 298.257223563
)

var (
	ecc  = math.Sqrt(flattening * (2 - flattening)) // eccentricity
	n    = flattening / (2 - flattening)            // third flattening
	rect = semiMajor / (1 + n) * (1 + n*n/4 + n*n*n*n/64 + n*n*n*n*n*n/256)

	// Series coefficients for the conformal-to-rectifying (alpha) and
	// rectifying-to-conformal (beta) mappings, alpha[j-1] = αj.
	alpha = krueger(
		[6]float64{1. / 2, -2. / 3, 5. / 16, 41. / 180, -127. / 288, 7891. / 37800},
		[5]float64{13. / 48, -3. / 5, 557. / 1440, 281. / 630, -1983433. / 1935360},
		[4]float64{61. / 240, -103. / 140, 15061. / 26880, 167603. / 181440},
		[3]float64{49561. / 161280, -179. / 168, 6601661. / 7257600},
		[2]float64{34729. / 80640, -3418889. / 1995840},
		212378941./319334400,
	)
	beta = krueger(
		[6]float64{1. / 2, -2. / 3, 37. / 96, -1. / 360, -81. / 512, 96199. / 604800},
		[5]float64{1. / 48, 1. / 15, -437. / 1440, 46. / 105, -1118711. / 3870720},
		[4]float64{17. / 480, -37. / 840, -209. / 4480, 5569. / 90720},
		[3]float64{4397. / 161280, -11. / 504, -830251. / 7257600},
		[2]float64{4583. / 161280, -108847. / 3991680},
		20648693./638668800,
	)
)

// krueger evaluates the coefficient polynomials in n: c1 starts at n¹, c2
// at n², and so on.
func krueger(c1 [6]float64, c2 [5]float64, c3 [4]float64, c4 [3]float64, c5 [2]float64, c6 float64) [6]float64 {
	poly := func(start int, cs []float64) float64 {
		sum := 0.0
		for i, c := range cs {
			sum += c * math.Pow(n, float64(start+i))
		}
		return sum
	}
	return [6]float64{poly(1, c1[:]), poly(2, c2[:]), poly(3, c3[:]), poly(4, c4[:]), poly(5, c5[:]), poly(6, []float64{c6})}
}

// NewProjector returns a projection centred on lon0, lat0 (degrees), such as
// the middle of the region. That point maps to (0, 0).
func NewProjector(lon0, lat0 float64) Projector {
	p := Projector{lon0: degToRad(lon0)}
	_, p.y0 = p.Forward(lon0, lat0)
	return p
}

// Forward converts lon/lat in degrees to x (metres east of the centre) and
// y (metres north of it).
func (p Projector) Forward(lon, lat float64) (x, y float64) {
	lam := degToRad(lon) - p.lon0
	tauP := conformal(math.Tan(degToRad(lat)))
	xiP := math.Atan2(tauP, math.Cos(lam))
	etaP := math.Asinh(math.Sin(lam) / math.Hypot(tauP, math.Cos(lam)))
	xi, eta := xiP, etaP
	for j, a := range alpha {
		k := 2 * float64(j+1)
		xi += a * math.Sin(k*xiP) * math.Cosh(k*etaP)
		eta += a * math.Cos(k*xiP) * math.Sinh(k*etaP)
	}
	return rect * eta, rect*xi - p.y0
}

// Inverse converts x/y in metres back to lon/lat in degrees.
func (p Projector) Inverse(x, y float64) (lon, lat float64) {
	xi, eta := (y+p.y0)/rect, x/rect
	xiP, etaP := xi, eta
	for j, b := range beta {
		k := 2 * float64(j+1)
		xiP -= b * math.Sin(k*xi) * math.Cosh(k*eta)
		etaP -= b * math.Cos(k*xi) * math.Sinh(k*eta)
	}
	tauP := math.Sin(xiP) / math.Hypot(math.Sinh(etaP), math.Cos(xiP))
	lam := math.Atan2(math.Sinh(etaP), math.Cos(xiP))
	return radToDeg(p.lon0 + lam), radToDeg(math.Atan(geographic(tauP)))
}

// conformal maps tan(latitude) to tan(conformal latitude).
func conformal(tau float64) float64 {
	sigma := math.Sinh(ecc * math.Atanh(ecc*tau/math.Hypot(1, tau)))
	return tau*math.Hypot(1, sigma) - sigma*math.Hypot(1, tau)
}

// geographic inverts conformal by Newton's method; two or three steps
// reach full float64 precision.
func geographic(tauP float64) float64 {
	tau := tauP
	for range 5 {
		d := (tauP - conformal(tau)) / math.Hypot(1, conformal(tau)) *
			(1 + (1-ecc*ecc)*tau*tau) / ((1 - ecc*ecc) * math.Hypot(1, tau))
		tau += d
		if math.Abs(d) < 1e-14*math.Max(1, math.Abs(tau)) {
			break
		}
	}
	return tau
}

func degToRad(deg float64) float64 { return deg * math.Pi / 180 }
func radToDeg(rad float64) float64 { return rad * 180 / math.Pi }
