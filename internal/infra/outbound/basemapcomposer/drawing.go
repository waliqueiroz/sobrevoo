package basemapcomposer

import (
	"image"
	"image/color"
	"math"
	"sort"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// roadStyle is how one road class is drawn: its width on the ground, the
// casing drawn under it (a wider, darker line that separates it from what
// is below, when hasCasing) and the fill drawn over the casing. The styles
// follow the prototype maps this feature replaces: over satellite imagery
// the roads are translucent, so the ground still shows through; over the
// hillshade they are the opaque colors of a street map.
type roadStyle struct {
	widthMeters float64
	casing      color.NRGBA
	hasCasing   bool
	fill        color.NRGBA
}

// roadClasses lists the road classes from the least to the most important:
// the order they are drawn in, so a motorway crosses over a path, never
// under it.
var roadClasses = []string{
	"steps", "path", "footway", "cycleway", "track", "pedestrian",
	"service", "living_street", "residential", "unclassified", "road",
	"construction", "tertiary_link", "tertiary", "secondary_link",
	"secondary", "primary_link", "primary", "trunk_link", "trunk",
	"motorway_link", "motorway",
}

// hybridRoads are the road styles over satellite imagery.
var hybridRoads = map[string]roadStyle{
	"steps":          {widthMeters: 1.5, fill: color.NRGBA{176, 150, 120, 255}},
	"path":           {widthMeters: 2.0, fill: color.NRGBA{230, 215, 190, 190}},
	"footway":        {widthMeters: 2.0, fill: color.NRGBA{176, 150, 120, 255}},
	"cycleway":       {widthMeters: 2.0, fill: color.NRGBA{180, 200, 170, 190}},
	"track":          {widthMeters: 2.5, fill: color.NRGBA{230, 210, 180, 200}},
	"pedestrian":     {widthMeters: 3.5, fill: color.NRGBA{230, 220, 200, 200}},
	"service":        {widthMeters: 3.5, casing: color.NRGBA{60, 58, 55, 140}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 200}},
	"living_street":  {widthMeters: 4.0, casing: color.NRGBA{60, 58, 55, 140}, hasCasing: true, fill: color.NRGBA{240, 240, 230, 205}},
	"residential":    {widthMeters: 4.5, casing: color.NRGBA{60, 58, 55, 160}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 215}},
	"unclassified":   {widthMeters: 5.0, casing: color.NRGBA{60, 58, 55, 160}, hasCasing: true, fill: color.NRGBA{255, 252, 240, 225}},
	"road":           {widthMeters: 4.5, casing: color.NRGBA{60, 58, 55, 160}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 215}},
	"construction":   {widthMeters: 4.0, fill: color.NRGBA{220, 200, 180, 180}},
	"tertiary_link":  {widthMeters: 4.5, casing: color.NRGBA{70, 62, 50, 170}, hasCasing: true, fill: color.NRGBA{255, 240, 200, 230}},
	"tertiary":       {widthMeters: 6.0, casing: color.NRGBA{70, 62, 50, 170}, hasCasing: true, fill: color.NRGBA{255, 240, 200, 235}},
	"secondary_link": {widthMeters: 5.5, casing: color.NRGBA{90, 70, 45, 180}, hasCasing: true, fill: color.NRGBA{250, 217, 130, 235}},
	"secondary":      {widthMeters: 7.0, casing: color.NRGBA{90, 70, 45, 180}, hasCasing: true, fill: color.NRGBA{250, 217, 130, 240}},
	"primary_link":   {widthMeters: 5.0, casing: color.NRGBA{90, 70, 45, 180}, hasCasing: true, fill: color.NRGBA{247, 200, 115, 240}},
	"primary":        {widthMeters: 8.0, casing: color.NRGBA{90, 70, 45, 180}, hasCasing: true, fill: color.NRGBA{247, 200, 115, 245}},
	"trunk_link":     {widthMeters: 6.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 190, 105, 255}},
	"trunk":          {widthMeters: 10.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 190, 105, 255}},
	"motorway_link":  {widthMeters: 6.0, casing: color.NRGBA{180, 110, 70, 255}, hasCasing: true, fill: color.NRGBA{240, 170, 100, 255}},
	"motorway":       {widthMeters: 11.0, casing: color.NRGBA{180, 110, 70, 255}, hasCasing: true, fill: color.NRGBA{240, 170, 100, 255}},
}

// mapRoads are the road styles over the hillshade: opaque, a little wider,
// with light casings, as a street map draws them.
var mapRoads = map[string]roadStyle{
	"steps":          {widthMeters: 1.5, fill: color.NRGBA{176, 150, 120, 255}},
	"path":           {widthMeters: 2.0, fill: color.NRGBA{176, 150, 120, 255}},
	"footway":        {widthMeters: 2.0, fill: color.NRGBA{176, 150, 120, 255}},
	"cycleway":       {widthMeters: 2.0, fill: color.NRGBA{150, 180, 150, 255}},
	"track":          {widthMeters: 3.0, fill: color.NRGBA{190, 165, 130, 255}},
	"pedestrian":     {widthMeters: 4.0, fill: color.NRGBA{235, 228, 215, 255}},
	"service":        {widthMeters: 4.0, casing: color.NRGBA{178, 168, 150, 255}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 255}},
	"living_street":  {widthMeters: 4.5, casing: color.NRGBA{178, 168, 150, 255}, hasCasing: true, fill: color.NRGBA{245, 245, 238, 255}},
	"residential":    {widthMeters: 5.5, casing: color.NRGBA{178, 168, 150, 255}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 255}},
	"unclassified":   {widthMeters: 6.0, casing: color.NRGBA{172, 160, 140, 255}, hasCasing: true, fill: color.NRGBA{255, 252, 240, 255}},
	"road":           {widthMeters: 5.5, casing: color.NRGBA{178, 168, 150, 255}, hasCasing: true, fill: color.NRGBA{255, 255, 255, 255}},
	"construction":   {widthMeters: 4.5, fill: color.NRGBA{225, 210, 195, 255}},
	"tertiary_link":  {widthMeters: 5.5, casing: color.NRGBA{168, 154, 130, 255}, hasCasing: true, fill: color.NRGBA{255, 248, 220, 255}},
	"tertiary":       {widthMeters: 7.0, casing: color.NRGBA{168, 154, 130, 255}, hasCasing: true, fill: color.NRGBA{255, 248, 220, 255}},
	"secondary_link": {widthMeters: 6.0, casing: color.NRGBA{210, 170, 110, 255}, hasCasing: true, fill: color.NRGBA{250, 217, 130, 255}},
	"secondary":      {widthMeters: 8.0, casing: color.NRGBA{210, 170, 110, 255}, hasCasing: true, fill: color.NRGBA{250, 217, 130, 255}},
	"primary_link":   {widthMeters: 6.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 200, 115, 255}},
	"primary":        {widthMeters: 9.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 200, 115, 255}},
	"trunk_link":     {widthMeters: 7.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 190, 105, 255}},
	"trunk":          {widthMeters: 10.0, casing: color.NRGBA{205, 150, 90, 255}, hasCasing: true, fill: color.NRGBA{247, 190, 105, 255}},
	"motorway_link":  {widthMeters: 7.0, casing: color.NRGBA{190, 120, 80, 255}, hasCasing: true, fill: color.NRGBA{240, 170, 100, 255}},
	"motorway":       {widthMeters: 11.0, casing: color.NRGBA{190, 120, 80, 255}, hasCasing: true, fill: color.NRGBA{240, 170, 100, 255}},
}

// The colors water is drawn in, the same over imagery and over the
// hillshade: a body of water a little paler than a waterway line.
var (
	waterFillColor = color.NRGBA{140, 185, 225, 255}
	waterLineColor = color.NRGBA{120, 175, 222, 255}
)

// waterWidthMeters is how wide a waterway class is drawn.
func waterWidthMeters(class string) float64 {
	switch class {
	case "river":
		return 6
	case "canal":
		return 4
	case "stream":
		return 3
	case "ditch", "drain":
		return 2
	default:
		return 3
	}
}

// placeLabelMeters is the height a place label is drawn at, in meters of
// ground, by the kind of place: a city names itself bigger than a hamlet.
func placeLabelMeters(class string) float64 {
	switch class {
	case "city":
		return 130
	case "town":
		return 110
	case "village":
		return 96
	case "suburb", "island":
		return 72
	case "neighbourhood":
		return 60
	case "hamlet":
		return 54
	default:
		return 48
	}
}

// drawFeatures draws the water, then the roads (every casing before any
// fill, least important class first), then the place labels, over canvas.
func drawFeatures(canvas *image.RGBA, projection projection, request domain.ComposeRequest) {
	styles := hybridRoads
	if request.Style == domain.BuildStyleMap {
		styles = mapRoads
	}
	painter := newPainter(canvas)

	var roads, places []domain.VectorFeature
	for _, feature := range request.Features {
		switch feature.Kind {
		case domain.FeatureKindWater:
			points := projectedPoints(projection, feature.Points)
			if feature.Closed {
				painter.fillPolygon(points, waterFillColor)
			} else {
				painter.stroke(points, waterWidthMeters(feature.Class)/projection.resolution, waterLineColor)
			}
		case domain.FeatureKindRoad:
			roads = append(roads, feature)
		case domain.FeatureKindPlace:
			places = append(places, feature)
		}
	}

	byClass := make(map[string][]domain.VectorFeature)
	for _, road := range roads {
		class := road.Class
		if _, known := styles[class]; !known {
			class = "residential"
		}
		byClass[class] = append(byClass[class], road)
	}
	for _, class := range roadClasses {
		style := styles[class]
		if !style.hasCasing {
			continue
		}
		width := math.Max(2, (style.widthMeters+1.6)/projection.resolution)
		for _, road := range byClass[class] {
			painter.strokeInto(projectedPoints(projection, road.Points), width)
		}
		painter.flush(style.casing)
	}
	for _, class := range roadClasses {
		style := styles[class]
		width := math.Max(1, style.widthMeters/projection.resolution)
		for _, road := range byClass[class] {
			painter.strokeInto(projectedPoints(projection, road.Points), width)
		}
		painter.flush(style.fill)
	}

	if request.Labels == domain.LabelModePlaces {
		drawLabels(canvas, projection, request.Style, places)
	}
}

// projectedPoints is a feature's geometry in canvas pixels.
func projectedPoints(projection projection, coordinates []domain.Coordinate) []point {
	points := make([]point, len(coordinates))
	for i, coordinate := range coordinates {
		x, y := projection.point(coordinate)
		points[i] = point{x: x, y: y}
	}
	return points
}

// point is a canvas position in pixels, fractional.
type point struct {
	x, y float64
}

// painter draws lines and polygons onto a canvas with alpha blending. A
// line pass first gathers its coverage in a mask — the most any of its
// segments covers each pixel — and only then blends, so overlapping
// segments and joints never darken a translucent color twice.
type painter struct {
	canvas  *image.RGBA
	mask    []uint8
	touched []int
}

func newPainter(canvas *image.RGBA) *painter {
	bounds := canvas.Bounds()
	return &painter{canvas: canvas, mask: make([]uint8, bounds.Dx()*bounds.Dy())}
}

// stroke draws one polyline in color, width pixels wide, with round caps
// and joints and anti-aliased edges.
func (p *painter) stroke(points []point, width float64, fill color.NRGBA) {
	p.strokeInto(points, width)
	p.flush(fill)
}

// strokeInto gathers the coverage of one polyline into the mask; flush
// blends everything gathered since the last flush in one color.
func (p *painter) strokeInto(points []point, width float64) {
	radius := width / 2
	for i := 0; i+1 < len(points); i++ {
		p.strokeSegment(points[i], points[i+1], radius)
	}
	if len(points) == 1 {
		p.strokeSegment(points[0], points[0], radius)
	}
}

func (p *painter) strokeSegment(from, to point, radius float64) {
	bounds := p.canvas.Bounds()
	minX := max(bounds.Min.X, int(math.Floor(math.Min(from.x, to.x)-radius-1)))
	maxX := min(bounds.Max.X-1, int(math.Ceil(math.Max(from.x, to.x)+radius+1)))
	minY := max(bounds.Min.Y, int(math.Floor(math.Min(from.y, to.y)-radius-1)))
	maxY := min(bounds.Max.Y-1, int(math.Ceil(math.Max(from.y, to.y)+radius+1)))

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			distance := distanceToSegment(point{x: float64(x) + 0.5, y: float64(y) + 0.5}, from, to)
			coverage := math.Min(1, math.Max(0, radius+0.5-distance))
			if coverage == 0 {
				continue
			}
			index := p.canvas.PixOffset(x, y) / 4
			if value := uint8(coverage * 255); value > p.mask[index] {
				if p.mask[index] == 0 {
					p.touched = append(p.touched, index)
				}
				p.mask[index] = value
			}
		}
	}
}

// flush blends the gathered coverage onto the canvas in fill and empties
// the mask for the next pass.
func (p *painter) flush(fill color.NRGBA) {
	for _, index := range p.touched {
		alpha := float64(fill.A) / 255 * float64(p.mask[index]) / 255
		p.blend(index*4, fill, alpha)
		p.mask[index] = 0
	}
	p.touched = p.touched[:0]
}

// fillPolygon fills a closed ring of points in fill, scanline by scanline.
func (p *painter) fillPolygon(points []point, fill color.NRGBA) {
	if len(points) < 3 {
		return
	}
	bounds := p.canvas.Bounds()
	minY, maxY := points[0].y, points[0].y
	for _, vertex := range points {
		minY = math.Min(minY, vertex.y)
		maxY = math.Max(maxY, vertex.y)
	}
	alpha := float64(fill.A) / 255
	for y := max(bounds.Min.Y, int(math.Floor(minY))); y <= min(bounds.Max.Y-1, int(math.Ceil(maxY))); y++ {
		scanline := float64(y) + 0.5
		var crossings []float64
		for i := 0; i < len(points); i++ {
			from, to := points[i], points[(i+1)%len(points)]
			if (from.y <= scanline && to.y > scanline) || (to.y <= scanline && from.y > scanline) {
				crossings = append(crossings, from.x+(scanline-from.y)/(to.y-from.y)*(to.x-from.x))
			}
		}
		sort.Float64s(crossings)
		for i := 0; i+1 < len(crossings); i += 2 {
			from := max(bounds.Min.X, int(math.Ceil(crossings[i]-0.5)))
			to := min(bounds.Max.X-1, int(math.Floor(crossings[i+1]-0.5)))
			for x := from; x <= to; x++ {
				p.blend(p.canvas.PixOffset(x, y), fill, alpha)
			}
		}
	}
}

// blend paints fill at alpha (0 to 1) over the canvas pixel at offset.
func (p *painter) blend(offset int, fill color.NRGBA, alpha float64) {
	if alpha <= 0 {
		return
	}
	pix := p.canvas.Pix
	pix[offset] = clampByte(float64(fill.R)*alpha + float64(pix[offset])*(1-alpha))
	pix[offset+1] = clampByte(float64(fill.G)*alpha + float64(pix[offset+1])*(1-alpha))
	pix[offset+2] = clampByte(float64(fill.B)*alpha + float64(pix[offset+2])*(1-alpha))
	pix[offset+3] = clampByte(255*alpha + float64(pix[offset+3])*(1-alpha))
}

// distanceToSegment is how far at is from the segment from–to.
func distanceToSegment(at, from, to point) float64 {
	dx, dy := to.x-from.x, to.y-from.y
	lengthSquared := dx*dx + dy*dy
	if lengthSquared == 0 {
		return math.Hypot(at.x-from.x, at.y-from.y)
	}
	t := math.Min(1, math.Max(0, ((at.x-from.x)*dx+(at.y-from.y)*dy)/lengthSquared))
	return math.Hypot(at.x-(from.x+t*dx), at.y-(from.y+t*dy))
}

// drawLabels draws the name of every place, centered on it, in the embedded
// Go Regular font — no system font is depended on — with a halo that keeps
// it readable over imagery or relief. The biggest places are drawn first,
// so a hamlet never paints over a city.
func drawLabels(canvas *image.RGBA, projection projection, style domain.BuildStyle, places []domain.VectorFeature) {
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return
	}
	fill, halo := color.NRGBA{255, 255, 255, 255}, color.NRGBA{40, 40, 40, 220}
	if style == domain.BuildStyleMap {
		fill, halo = color.NRGBA{70, 66, 60, 255}, color.NRGBA{245, 246, 240, 220}
	}

	ordered := make([]domain.VectorFeature, len(places))
	copy(ordered, places)
	sort.SliceStable(ordered, func(i, j int) bool {
		return placeLabelMeters(ordered[i].Class) > placeLabelMeters(ordered[j].Class)
	})

	faces := make(map[int]font.Face)
	for _, place := range ordered {
		if place.Name == "" || len(place.Points) == 0 {
			continue
		}
		x, y := projection.point(place.Points[0])
		size := int(math.Round(placeLabelMeters(place.Class) / projection.resolution))
		size = min(240, max(10, size))
		face, ok := faces[size]
		if !ok {
			face, err = opentype.NewFace(parsed, &opentype.FaceOptions{
				Size: float64(size), DPI: 72, Hinting: font.HintingFull,
			})
			if err != nil {
				return
			}
			faces[size] = face
		}
		drawLabel(canvas, face, place.Name, x, y, fill, halo)
	}
}

// drawLabel draws one name centered at (x, y): the halo first, offset in
// every direction, then the name itself.
func drawLabel(canvas *image.RGBA, face font.Face, name string, x, y float64, fill, halo color.NRGBA) {
	width := font.MeasureString(face, name).Ceil()
	ascent := face.Metrics().Ascent.Ceil()
	descent := face.Metrics().Descent.Ceil()
	originX := int(math.Round(x)) - width/2
	originY := int(math.Round(y)) + (ascent-descent)/2

	drawer := font.Drawer{Dst: canvas, Face: face}
	haloRadius := max(1, ascent/10)
	drawer.Src = image.NewUniform(halo)
	for dy := -haloRadius; dy <= haloRadius; dy++ {
		for dx := -haloRadius; dx <= haloRadius; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			drawer.Dot = fixed.P(originX+dx, originY+dy)
			drawer.DrawString(name)
		}
	}
	drawer.Src = image.NewUniform(fill)
	drawer.Dot = fixed.P(originX, originY)
	drawer.DrawString(name)
}
