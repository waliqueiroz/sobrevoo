package application

import (
	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen -destination mockapplication/photo_service.go -package mockapplication . PhotoService

// PhotoService loads the photos of a flight (020-track-photos): it reads
// them through the domain.PhotoReader port and matches them to a camera
// plan by the clock. Like every service it only orchestrates — where a
// photo stands, which photos are left out and how they group into pins
// live in internal/domain.
type PhotoService interface {
	// Load reads the photos at paths (files and directories) and places
	// them on plan under config. Photos that cannot be used are warnings,
	// never a silent drop; a path that does not exist, an invalid config
	// and a plan without the activity's clock are errors. No paths is an
	// empty set and no warnings.
	Load(plan domain.CameraPlan, paths []string, config domain.PhotoConfig) (domain.PhotoSet, []domain.PhotoWarning, error)
}

type photoService struct {
	reader domain.PhotoReader
}

// NewPhotoService creates a PhotoService backed by the given port.
func NewPhotoService(reader domain.PhotoReader) PhotoService {
	return &photoService{reader: reader}
}

func (s *photoService) Load(plan domain.CameraPlan, paths []string, config domain.PhotoConfig) (domain.PhotoSet, []domain.PhotoWarning, error) {
	if len(paths) == 0 {
		return domain.PhotoSet{}, nil, nil
	}
	if err := config.Validate(); err != nil {
		return domain.PhotoSet{}, nil, err
	}
	photos, warnings, err := s.reader.Read(paths)
	if err != nil {
		return domain.PhotoSet{}, warnings, err
	}
	// A camera clock that was off is corrected before matching, so the
	// placed instant, the pin and the set identity all carry the
	// corrected time.
	if config.TimeShift != 0 {
		for i := range photos {
			photos[i].TakenAt = photos[i].TakenAt.Add(config.TimeShift)
		}
	}
	placed, placeWarnings, err := domain.PlacePhotos(plan, photos, config)
	warnings = append(warnings, placeWarnings...)
	if err != nil {
		return domain.PhotoSet{}, warnings, err
	}
	return domain.NewPhotoSet(placed, config), warnings, nil
}
