package model

// BotPresentation is the owner's buyer-facing shop identity and menu preferences.
type BotPresentation struct {
	DisableReminders bool              `json:"disableReminders"`
	BrandName        string            `json:"brandName"`
	WelcomeEN        string            `json:"welcomeEN"`
	Announcement     string            `json:"announcement"`
	SupportURL       string            `json:"supportURL"`
	TutorialURL      string            `json:"tutorialURL"`
	DefaultLanguage  string            `json:"defaultLanguage"`
	MenuLayout       string            `json:"menuLayout"`
	HideTrial        bool              `json:"hideTrial"`
	HideSupport      bool              `json:"hideSupport"`
	HideTutorial     bool              `json:"hideTutorial"`
	Labels           map[string]string `json:"labels"`
	ButtonStyles     map[string]string `json:"buttonStyles"`
	WelcomeImage     string            `json:"welcomeImage"`
	PlansImage       string            `json:"plansImage"`
}
