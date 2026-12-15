package group

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// Candidate describes one image of a cluster for the keep score.
type Candidate struct {
	Path   string
	Format string // png, jpeg or gif
	Width  int
	Height int
	Bytes  int64
}

// Score is the keep score of one candidate with the reasons behind it.
type Score struct {
	Total   float64  `json:"total"`
	Reasons []string `json:"reasons"`
}

// Weights of the keep score. Resolution matters most: a larger copy holds
// detail a smaller one has lost for good. The format comes next: PNG is
// lossless, JPEG is lossy but full color, GIF is limited to 256 colors.
// File size breaks ties between copies of the same format and dimensions,
// where the larger file was saved at a higher quality.
const (
	weightResolution = 60.0
	weightFormat     = 25.0
	weightBytes      = 15.0
)

var formatScore = map[string]float64{"png": 1.0, "jpeg": 0.6, "gif": 0.2}

// Rank scores the candidates of one cluster and returns them best first
// (indices into c) together with each candidate's score.
func Rank(c []Candidate) ([]int, []Score) {
	scores := make([]Score, len(c))
	if len(c) == 0 {
		return nil, scores
	}
	maxPixels := 1.0
	maxBytes := map[shape]int64{}
	peers := map[shape]int{}
	for _, x := range c {
		maxPixels = math.Max(maxPixels, float64(x.Width*x.Height))
		k := shapeOf(x)
		maxBytes[k] = max(maxBytes[k], x.Bytes)
		peers[k]++
	}
	for i, x := range c {
		res := float64(x.Width*x.Height) / maxPixels
		fs := formatScore[strings.ToLower(x.Format)]
		bs := 1.0
		if m := maxBytes[shapeOf(x)]; m > 0 {
			bs = float64(x.Bytes) / float64(m)
		}
		s := Score{Total: math.Round((weightResolution*res+weightFormat*fs+weightBytes*bs)*10) / 10}
		if res == 1 {
			s.Reasons = append(s.Reasons, "highest resolution")
		} else {
			s.Reasons = append(s.Reasons, "resolution "+pct(res)+" of the largest")
		}
		switch x.Format {
		case "png":
			s.Reasons = append(s.Reasons, "lossless png")
		case "jpeg":
			s.Reasons = append(s.Reasons, "lossy jpeg")
		case "gif":
			s.Reasons = append(s.Reasons, "gif, 256 colors at most")
		}
		if bs == 1 && x.Format == "jpeg" && peers[shapeOf(x)] > 1 {
			s.Reasons = append(s.Reasons, "highest jpeg quality")
		}
		scores[i] = s
	}
	order := make([]int, len(c))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if sa, sb := scores[a].Total, scores[b].Total; sa != sb {
			if sa > sb {
				return -1
			}
			return 1
		}
		return strings.Compare(c[a].Path, c[b].Path)
	})
	return order, scores
}

// shape groups candidates whose file sizes are comparable: same format
// and same dimensions.
type shape struct {
	format string
	w, h   int
}

func shapeOf(c Candidate) shape { return shape{c.Format, c.Width, c.Height} }

func pct(f float64) string {
	p := int(math.Round(f * 100))
	if p < 1 {
		p = 1
	}
	return strconv.Itoa(p) + "%"
}
