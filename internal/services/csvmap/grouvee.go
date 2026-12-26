package csvmap

import "github.com/drzero42/nexorious/internal/enum"

// Grouvee returns the preset Config for a Grouvee CSV export. Grouvee exports an
// IGDB id per row (direct match, #1022). Its shelves and platforms columns are
// JSON objects whose keys carry the data, and its dates column is a JSON play-log
// (seconds_played -> hours_played, level_of_completion -> play_status override).
// See docs/grouvee-import.md.
func Grouvee() Config {
	return Config{
		Signature: []string{
			"shelves", "date_added_to_collection", "review_platform", "giantbomb_id", "igdb_id",
		},
		Columns: ColumnMap{
			Title:     "name",
			IGDBID:    "igdb_id",
			Rating:    "rating",
			CreatedAt: "date_added_to_collection",
		},
		Status: StatusConfig{
			Column: &StatusColumn{
				Column: "shelves",
				Format: FormatJSONKeys,
				ValueMap: map[string]enum.PlayStatus{
					"playing": enum.PlayStatusInProgress,
					"played":  enum.PlayStatusCompleted,
					"backlog": enum.PlayStatusNotStarted,
				},
				Wishlist:   []string{"wish list"},
				Precedence: []string{"playing", "played", "backlog"},
				Default:    enum.PlayStatusNotStarted,
			},
		},
		PlayLog: &PlayLogConfig{
			Column:          "dates",
			SecondsField:    "seconds_played",
			CompletionField: "level_of_completion",
			CompletionMap: map[string]enum.PlayStatus{
				"main story":          enum.PlayStatusCompleted,
				"main story + extras": enum.PlayStatusMastered,
				"100% completion":     enum.PlayStatusDominated,
			},
		},
		Platform: PlatformConfig{
			Simple: &PlatformSimple{
				PlatformColumn: "platforms",
				PlatformFormat: FormatJSONKeys,
				// Named as IGDB names them: every IGDB platform in
				// platform_igdb_ids needs its name here.
				PlatformMap: map[string]string{
					"pc (microsoft windows)":              "pc-windows",
					"playstation 5":                       "playstation-5",
					"playstation 4":                       "playstation-4",
					"playstation 3":                       "playstation-3",
					"playstation 2":                       "playstation-2",
					"playstation":                         "playstation",
					"playstation vita":                    "playstation-vita",
					"xbox series x|s":                     "xbox-series",
					"xbox one":                            "xbox-one",
					"xbox 360":                            "xbox-360",
					"xbox":                                "xbox",
					"nintendo switch":                     "nintendo-switch",
					"nintendo switch 2":                   "nintendo-switch-2",
					"wii":                                 "nintendo-wii",
					"wii u":                               "nintendo-wii-u",
					"nintendo 64":                         "nintendo-64",
					"nintendo gamecube":                   "nintendo-gamecube",
					"nintendo ds":                         "nintendo-ds",
					"nintendo 3ds":                        "nintendo-3ds",
					"mac":                                 "mac",
					"linux":                               "pc-linux",
					"ios":                                 "ios",
					"android":                             "android",
					"nintendo entertainment system":       "nintendo-nes",
					"super nintendo entertainment system": "nintendo-snes",
					"game boy":                            "nintendo-game-boy",
					"game boy color":                      "nintendo-game-boy-color",
					"game boy advance":                    "nintendo-game-boy-advance",
					"playstation portable":                "playstation-psp",
					"dreamcast":                           "sega-dreamcast",
					"sega mega drive/genesis":             "sega-genesis",
					"web browser":                         "web-browser",
					// Headsets and regional variants
					"playstation vr":              "playstation-4",
					"playstation vr2":             "playstation-5",
					"steamvr":                     "pc-windows",
					"oculus rift":                 "pc-windows",
					"oculus vr":                   "pc-windows",
					"windows mixed reality":       "pc-windows",
					"family computer":             "nintendo-nes",
					"family computer disk system": "nintendo-nes",
					"super famicom":               "nintendo-snes",
					"satellaview":                 "nintendo-snes",
					"64dd":                        "nintendo-64",
					"e-reader / card-e reader":    "nintendo-game-boy-advance",
					"nintendo dsi":                "nintendo-ds",
					"new nintendo 3ds":            "nintendo-3ds",
					"gear vr":                     "android",
					"daydream":                    "android",
					"oculus quest":                "meta-quest",
					"meta quest 2":                "meta-quest",
					"meta quest 3":                "meta-quest",
				},
			},
		},
		Notes: NotesConfig{
			TitleColumn: "review_title",
			Column:      "review",
		},
		Rating:   &RatingConfig{Scale: 5, Truncate: false},
		Grouping: GroupingConfig{MergeByTitle: false},
	}
}
