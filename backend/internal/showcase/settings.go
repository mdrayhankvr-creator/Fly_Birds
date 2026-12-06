package showcase

import "github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/school"

// settingsRoundTrip turns the saved settings back into the input the settings
// screen sends, so saving one field keeps every other value — the school's
// name, logo, colours, taglines and head teacher are never rewritten here.
func settingsRoundTrip(s school.SchoolSettings) school.SettingsInput {
	str := func(v string) *string { return &v }
	flag := func(v bool) *bool { return &v }
	in := school.SettingsInput{
		NameEN:              s.NameEN,
		NameBN:              s.NameBN,
		LogoURL:             s.LogoURL,
		Address:             s.Address,
		Phone:               s.Phone,
		Email:               s.Email,
		PreferredLanguage:   s.PreferredLanguage,
		PrimaryColor:        s.PrimaryColor,
		SecondaryColor:      s.SecondaryColor,
		DashboardTheme:      s.DashboardTheme,
		GradingSchemeID:     s.GradingSchemeID,
		TaglineEN:           str(s.TaglineEN),
		TaglineBN:           str(s.TaglineBN),
		EIIN:                str(s.EIIN),
		AddressBN:           str(s.AddressBN),
		MapURL:              str(s.MapURL),
		HeadTeacherNameEN:   str(s.HeadTeacherNameEN),
		HeadTeacherNameBN:   str(s.HeadTeacherNameBN),
		TranscriptBorder:    flag(s.TranscriptBorder),
		TranscriptWatermark: flag(s.TranscriptWatermark),
		StudentPhotoUploads: flag(s.StudentPhotoUploads),
	}
	if s.FoundedYear != nil {
		year := *s.FoundedYear
		in.FoundedYear = &year
	}
	return in
}
