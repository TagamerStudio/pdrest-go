package pdrest

import (
	"errors"
	"fmt"
	"strings"
)

func validateItems(items []GiveItem) error {
	if len(items) == 0 {
		return errors.New("at least one item must be provided")
	}
	for _, item := range items {
		if item.ItemID == "" {
			return errors.New("itemID must not be empty")
		}
		if item.Count <= 0 {
			return errors.New("count must be a positive integer")
		}
	}
	return nil
}

func validatePals(pals []GivePal) error {
	if len(pals) == 0 {
		return errors.New("at least one pal must be provided")
	}
	for _, pal := range pals {
		if pal.PalID == "" {
			return errors.New("palID must not be empty")
		}
		if pal.Level <= 0 {
			return errors.New("level must be a positive integer")
		}
	}
	return nil
}

func validateTemplates(templates []string) error {
	if len(templates) == 0 {
		return errors.New("at least one template must be provided")
	}
	for _, template := range templates {
		if template == "" {
			return errors.New("templates must not contain empty entries")
		}
	}
	return nil
}

func validatePalEggs(palEggs []GivePalEgg) error {
	if len(palEggs) == 0 {
		return errors.New("at least one pal egg must be provided")
	}
	for _, egg := range palEggs {
		if egg.EggID == "" {
			return errors.New("eggID must not be empty")
		}
		if (egg.PalID == "") == (egg.PalTemplate == "") {
			return errors.New("exactly one of palID or palTemplate must be provided")
		}
		if egg.Level < 0 {
			return errors.New("level must be a non-negative integer when provided")
		}
	}
	return nil
}

// technologyPayload validates technology IDs and returns the request payload:
// a single string or a string slice. The "All" token is only accepted alone.
func technologyPayload(technology []string) (any, error) {
	if len(technology) == 0 {
		return nil, errors.New("at least one technology must be provided")
	}
	for _, value := range technology {
		if value == "" {
			return nil, errors.New("technology values must be non-empty strings")
		}
	}
	if len(technology) == 1 {
		if strings.EqualFold(technology[0], "All") {
			return "All", nil
		}
		return technology[0], nil
	}
	for _, value := range technology {
		if strings.EqualFold(value, "All") {
			return nil, errors.New(`"All" is only valid when passed by itself`)
		}
	}
	return technology, nil
}

func validateProgressionRequest(request GiveProgressionRequest) error {
	if request.EXP < 0 {
		return errors.New("exp must be a non-negative integer")
	}
	if request.TechnologyPoints < 0 {
		return errors.New("technology_points must be a non-negative integer")
	}
	if request.AncientTechnologyPoints < 0 {
		return errors.New("ancient_technology_points must be a non-negative integer")
	}
	if err := validateRelics(request.Relics); err != nil {
		return err
	}
	if request.EXP == 0 && request.TechnologyPoints == 0 && request.AncientTechnologyPoints == 0 && len(request.Relics) == 0 {
		return errors.New("at least one progression field must be provided")
	}
	return nil
}

func validateRelics(relics map[string]int) error {
	for relicType, amount := range relics {
		if relicType == "" {
			return errors.New("relic type must not be empty")
		}
		if amount <= 0 {
			return fmt.Errorf("relic amount for %s must be a positive integer", relicType)
		}
	}
	return nil
}
