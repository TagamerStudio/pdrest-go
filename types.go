package pdrest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ErrorEnvelope is the error body documented by the PalDefender REST API.
type ErrorEnvelope struct {
	Error ErrorDetail `json:"Error"`
}

// ErrorDetail are the details of an API error.
type ErrorDetail struct {
	Code    string `json:"Code"`
	Message string `json:"Message"`
	Details any    `json:"Details"`
}

// APIError represents HTTP errors returned by the PalDefender REST API.
type APIError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int
	// Method is the HTTP method of the request.
	Method string
	// Path is the endpoint path of the request, including any query string.
	Path string
	// Envelope is the decoded documented error envelope, or nil when the
	// response body does not contain a JSON envelope with a non-empty Error.Code.
	Envelope *ErrorEnvelope
	// ResponseBody is the decoded body of the error response.
	ResponseBody any
}

// Error implements the error interface.
func (e *APIError) Error() string {
	return fmt.Sprintf("pdrest api error: status=%d method=%s path=%s body=%v", e.StatusCode, e.Method, e.Path, e.ResponseBody)
}

// VersionInfo describes the version of the PalDefender REST API.
type VersionInfo struct {
	Major       int    `json:"Major"`
	Minor       int    `json:"Minor"`
	Patch       int    `json:"Patch"`
	Build       int    `json:"Build"`
	Version     string `json:"Version"`
	VersionLong string `json:"VersionLong"`
	Beta        bool   `json:"Beta"`
}

// versionResponse wraps the version details returned by the API.
type versionResponse struct {
	Version VersionInfo `json:"Version"`
}

// Coordinates are a position in the world or on the map.
type Coordinates struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// GuildCampSummary summarizes a guild base camp.
type GuildCampSummary struct {
	ID       string      `json:"id"`
	WorldPos Coordinates `json:"world_pos"`
	MapPos   Coordinates `json:"map_pos"`
}

// GuildAdmin identifies the administrator of a guild.
type GuildAdmin struct {
	// ID is the admin PlayerUID.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GuildSummary summarizes a guild with counts and members.
type GuildSummary struct {
	Name        string             `json:"name"`
	Level       int                `json:"Level"`
	Admin       GuildAdmin         `json:"admin"`
	CampCount   int                `json:"camp_count"`
	Camps       []GuildCampSummary `json:"camps"`
	MemberCount int                `json:"member_count"`
	// Members are the PlayerUIDs of the guild members.
	Members []string `json:"members"`
}

// GuildsMeta describes the guild list returned by the API.
type GuildsMeta struct {
	GuildCount int `json:"GuildCount"`
}

// GuildsResponse maps the guild UUID to GuildSummary.
type GuildsResponse struct {
	Meta   GuildsMeta              `json:"Meta"`
	Guilds map[string]GuildSummary `json:"Guilds"`
}

// GuildMember describes a guild member.
type GuildMember struct {
	PlayerUID  string `json:"player_uid"`
	PlayerName string `json:"player_name"`
	Status     string `json:"status"`
}

// GuildCampPal is a worker pal of a base camp.
type GuildCampPal struct {
	Nickname string `json:"nickname"`
	PalID    string `json:"pal_id"`
	NpcID    string `json:"npc_id"`
	SkinID   string `json:"skin_id"`
	Gender   string `json:"gender"`
	Level    int    `json:"level"`
	Shiny    bool   `json:"shiny"`
	// PhysicalHealth is the physical health state. The JSON key matches the
	// official documentation spelling "phisical_health".
	PhysicalHealth string   `json:"phisical_health"`
	WorkerSick     string   `json:"worker_sick"`
	San            float64  `json:"san"`
	Imported       bool     `json:"imported"`
	Friendship     int      `json:"friendship"`
	ActiveSkills   []string `json:"active_skills"`
	LearntSkills   []string `json:"learnt_skills"`
	Passives       []string `json:"passives"`
}

// GuildCampDetail details a guild base camp.
type GuildCampDetail struct {
	ID       string      `json:"id"`
	WorldPos Coordinates `json:"world_pos"`
	MapPos   Coordinates `json:"map_pos"`
	Level    int         `json:"level"`
	State    string      `json:"state"`
	// Pals are the worker Pals of the base camp keyed by Pal instance ID.
	Pals map[string]GuildCampPal `json:"pals"`
	// Buildings is the building payload placeholder.
	Buildings string `json:"buildings"`
}

// GuildSlot is an item stored in a guild storage container slot.
type GuildSlot struct {
	ItemID string `json:"item_id"`
	Count  int    `json:"count"`
}

// GuildStorage represents the item container of a guild.
type GuildStorage struct {
	ContainerID string `json:"container_id"`
	// Current is the number of occupied slots.
	Current int `json:"current"`
	// Max is the total slot count.
	Max int `json:"max"`
	// Slots are the items keyed by slot index.
	Slots map[string]GuildSlot
}

// UnmarshalJSON captures the dynamic slot keys of the container.
func (g *GuildStorage) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*g = GuildStorage{}
	for key, value := range raw {
		if err := g.unmarshalKey(key, value); err != nil {
			return err
		}
	}
	return nil
}

func (g *GuildStorage) unmarshalKey(key string, value json.RawMessage) error {
	switch key {
	case "container_id":
		return json.Unmarshal(value, &g.ContainerID)
	case "current":
		return json.Unmarshal(value, &g.Current)
	case "max":
		return json.Unmarshal(value, &g.Max)
	}
	trimmed := bytes.TrimSpace(value)
	if len(trimmed) == 0 || trimmed[0] != '{' || !isSlotIndex(key) {
		return nil
	}
	if g.Slots == nil {
		g.Slots = map[string]GuildSlot{}
	}
	var slot GuildSlot
	if err := json.Unmarshal(value, &slot); err != nil {
		return err
	}
	g.Slots[key] = slot
	return nil
}

// isSlotIndex reports whether key is a numeric slot index.
func isSlotIndex(key string) bool {
	_, err := strconv.Atoi(key)
	return err == nil
}

// GuildExpeditions describes the guild expedition state.
type GuildExpeditions struct {
	// Finished is the number of finished expeditions.
	Finished int `json:"finished"`
	// Missions are the released mission flags keyed by mission ID.
	Missions map[string]bool `json:"missions"`
}

// ResearchProgress is the progress of a guild laboratory research.
type ResearchProgress struct {
	WorkAmount         float64 `json:"work_amount"`
	RequiredWorkAmount float64 `json:"required_work_amount"`
	// Percentage is the current work divided by the required work.
	Percentage float64 `json:"percentage"`
}

// GuildLaboratory describes the guild laboratory research state.
type GuildLaboratory struct {
	CurrentResearch string `json:"current_research"`
	// Researches are the active researches keyed by research ID.
	Researches map[string]ResearchProgress `json:"researches"`
}

// GuildDetail details a guild with members, base camps, and items.
type GuildDetail struct {
	Name        string            `json:"name"`
	Level       int               `json:"Level"`
	Admin       GuildAdmin        `json:"admin"`
	MemberCount int               `json:"member_count"`
	Members     []GuildMember     `json:"members"`
	CampCount   int               `json:"camp_count"`
	Camps       []GuildCampDetail `json:"camps"`
	// Items are the guild item storage data.
	Items       GuildStorage     `json:"items"`
	Expeditions GuildExpeditions `json:"expeditions"`
	Laboratory  GuildLaboratory  `json:"laboratory"`
}

// guildResponse wraps the guild details returned by the API.
type guildResponse struct {
	Guild GuildDetail `json:"Guild"`
}

// PlayerInfo describes a server player.
type PlayerInfo struct {
	// Name is the current or saved player name.
	Name string `json:"Name"`
	// IP is the player IP address, or an empty string when unavailable.
	IP string `json:"IP"`
	// PlayerUID is the player UID used by Palworld save data.
	PlayerUID string `json:"PlayerUID"`
	// UserId is the platform user ID, or an empty string when unavailable.
	// PalDefender v1.10.1 populates it for offline players too.
	UserId string `json:"UserId"`
	// GuildName is the guild name, or an empty string when unavailable.
	GuildName string `json:"GuildName"`
	// GuildUUID is the guild UUID, or a zero GUID when unavailable.
	GuildUUID string `json:"GuildUUID"`
	// Status is the saved player account state.
	Status string `json:"Status"`
	// WorldLocation is the current or last saved world coordinates.
	WorldLocation Coordinates `json:"WorldLocation"`
	// MapLocation is the converted map coordinates.
	MapLocation Coordinates `json:"MapLocation"`
}

// playerResponse wraps the player details returned by the API.
type playerResponse struct {
	Player PlayerInfo `json:"Player"`
}

// PlayersMeta describes the player list returned by the API.
type PlayersMeta struct {
	// PlayerCount is the number of player accounts returned.
	PlayerCount int `json:"PlayerCount"`
	// OnlineCount is the number of returned players currently online.
	OnlineCount int `json:"OnlineCount"`
}

// PlayersResponse lists the known players.
type PlayersResponse struct {
	Meta    PlayersMeta  `json:"Meta"`
	Players []PlayerInfo `json:"Players"`
}

// PalSouls are the pal soul ranks of a pal.
type PalSouls struct {
	Health     int `json:"Health"`
	Attack     int `json:"Attack"`
	Defense    int `json:"Defense"`
	CraftSpeed int `json:"CraftSpeed"`
}

// PalIVs are the IV values of a pal.
type PalIVs struct {
	Health      float64 `json:"Health"`
	AttackMelee float64 `json:"AttackMelee"`
	AttackShot  float64 `json:"AttackShot"`
	Defense     float64 `json:"Defense"`
}

// PalInstance represents a pal owned by a player.
type PalInstance struct {
	PalID string `json:"PalID"`
	// UniqueNPCID is the unique NPC ID, when present.
	UniqueNPCID string `json:"UniqueNPCID"`
	// Nickname is the custom pal nickname, or an empty string.
	Nickname string `json:"Nickname"`
	// SkinId is the skin ID, or an empty string.
	SkinId             string  `json:"SkinId"`
	Gender             string  `json:"Gender"`
	Level              int     `json:"Level"`
	Exp                int     `json:"Exp"`
	Shiny              bool    `json:"Shiny"`
	PartnerSkillLevel  int     `json:"PartnerSkillLevel"`
	CondensedPals      int     `json:"CondensedPals"`
	UnusedStatusPoints int     `json:"UnusedStatusPoints"`
	FriendshipPoints   int     `json:"FriendshipPoints"`
	PhysicalHealth     string  `json:"PhysicalHealth"`
	WorkerSick         string  `json:"WorkerSick"`
	ImportedCharacter  bool    `json:"ImportedCharacter"`
	HP                 float64 `json:"HP"`
	// MP is the current MP, when present.
	MP float64 `json:"MP"`
	// SP is the current stamina, when present.
	SP float64 `json:"SP"`
	// Shield is the current shield value, when present.
	Shield       float64  `json:"Shield"`
	Hunger       float64  `json:"Hunger"`
	MaxHunger    float64  `json:"MaxHunger"`
	SAN          float64  `json:"SAN"`
	Support      int      `json:"Support"`
	CraftSpeed   int      `json:"CraftSpeed"`
	PalSouls     PalSouls `json:"PalSouls"`
	IVs          PalIVs   `json:"IVs"`
	ActiveSkills []string `json:"ActiveSkills"`
	LearntSkills []string `json:"LearntSkills"`
	Passives     []string `json:"Passives"`
	// ExtraWorkSuitabilities are the additional work suitability ranks keyed by suitability ID.
	ExtraWorkSuitabilities map[string]int `json:"ExtraWorkSuitabilities"`
	DisableWorkPreferences []string       `json:"DisableWorkPreferences"`
	// TeamSlotIndex is the team slot index, only on team pals.
	TeamSlotIndex int `json:"team_slot_index"`
	// Page is the palbox page index, only on palbox pals.
	Page int `json:"page"`
	// Slot is the palbox slot index, only on palbox pals.
	Slot int `json:"slot"`
	// BaseCampSlotIndex is the base camp worker slot index, only on base camp pals.
	BaseCampSlotIndex int `json:"base_camp_slot_index"`
}

// PlayerBaseCamp details a player's base camp.
type PlayerBaseCamp struct {
	ID       string      `json:"id"`
	Level    int         `json:"level"`
	WorldPos Coordinates `json:"world_pos"`
	MapPos   Coordinates `json:"map_pos"`
	State    string      `json:"state"`
	// Pals are the worker Pals of the base camp keyed by Pal instance ID.
	Pals map[string]PalInstance `json:"pals"`
}

// PalsData groups the team, palbox, and base camps of a player.
type PalsData struct {
	// Team are the team pals keyed by Pal instance ID.
	Team map[string]PalInstance `json:"Team"`
	// Palbox are the palbox pals keyed by Pal instance ID.
	Palbox    map[string]PalInstance `json:"Palbox"`
	BaseCamps []PlayerBaseCamp       `json:"BaseCamps"`
}

// PlayerPalsMeta describes the pal data returned by the API.
type PlayerPalsMeta struct {
	PlayerUID string `json:"PlayerUID"`
	// Player is the player identifier supplied in the request path.
	Player        string `json:"Player"`
	TeamCount     int    `json:"TeamCount"`
	PalboxCount   int    `json:"PalboxCount"`
	BaseCampCount int    `json:"BaseCampCount"`
}

// PlayerPalsResponse groups the team, palbox, and base camps of a player.
type PlayerPalsResponse struct {
	Meta PlayerPalsMeta `json:"Meta"`
	Pals PalsData       `json:"Pals"`
}

// InventorySlot represents an item in an inventory slot.
type InventorySlot struct {
	ItemID string `json:"ItemID"`
	Count  int    `json:"Count"`
}

// InventorySection represents a section of a player's inventory.
type InventorySection struct {
	Available   bool                     `json:"Available"`
	ContainerID string                   `json:"ContainerID"`
	UsedSlots   int                      `json:"UsedSlots"`
	MaxSlots    int                      `json:"MaxSlots"`
	FreeSlots   int                      `json:"FreeSlots"`
	Slots       map[string]InventorySlot `json:"Slots"`
}

// PlayerInventory groups the inventory sections of a player.
type PlayerInventory struct {
	Items    InventorySection `json:"Items"`
	KeyItems InventorySection `json:"KeyItems"`
	Weapons  InventorySection `json:"Weapons"`
	Armor    InventorySection `json:"Armor"`
	Food     InventorySection `json:"Food"`
	DropSlot InventorySection `json:"DropSlot"`
}

// PlayerItemsMeta describes the inventory returned by the API.
type PlayerItemsMeta struct {
	PlayerUID string `json:"PlayerUID"`
	// Player is the player identifier supplied in the request path.
	Player string `json:"Player"`
}

// PlayerItemsResponse groups the inventory containers of a player.
type PlayerItemsResponse struct {
	Meta      PlayerItemsMeta `json:"Meta"`
	Inventory PlayerInventory `json:"Inventory"`
}

// PlayerTechsMeta describes the technology data returned by the API.
type PlayerTechsMeta struct {
	PlayerUID string `json:"PlayerUID"`
	// Player is the player identifier supplied in the request path.
	Player        string `json:"Player"`
	UnlockedCount int    `json:"UnlockedCount"`
	LockedCount   int    `json:"LockedCount"`
	TotalCount    int    `json:"TotalCount"`
}

// PlayerTechsData describes the technologies unlocked by a player.
type PlayerTechsData struct {
	Unlocked []string `json:"Unlocked"`
}

// PlayerTechsResponse describes the technologies of a player.
type PlayerTechsResponse struct {
	Meta  PlayerTechsMeta `json:"Meta"`
	Techs PlayerTechsData `json:"Techs"`
}

// ProgressionPlayer describes a player's level and experience.
type ProgressionPlayer struct {
	Level              int `json:"level"`
	Exp                int `json:"exp"`
	UnusedStatusPoints int `json:"unusedStatusPoints"`
}

// ProgressionCurrencies describes a player's currencies.
type ProgressionCurrencies struct {
	// Relics are the relic point totals keyed by relic type.
	Relics                  map[string]int `json:"relics"`
	TechnologyPoints        int            `json:"technologyPoints"`
	AncientTechnologyPoints int            `json:"ancientTechnologyPoints"`
}

// ProgressionBosses describes the player's progress against bosses.
type ProgressionBosses struct {
	TowerBossDefeatCounts map[string]int  `json:"towerBossDefeatCounts"`
	NormalBossDefeatFlags map[string]bool `json:"normalBossDefeatFlags"`
	RaidBossDefeatCounts  map[string]int  `json:"raidBossDefeatCounts"`
	TotalBossDefeatCount  int             `json:"totalBossDefeatCount"`
	PredatorDefeatCount   int             `json:"predatorDefeatCount"`
}

// ProgressionCaptures describes the player's pal captures.
type ProgressionCaptures struct {
	TribeCaptureCount     int            `json:"tribeCaptureCount"`
	PalCaptureCounts      map[string]int `json:"palCaptureCounts"`
	PalCaptureBonusCounts map[string]int `json:"palCaptureBonusCounts"`
	PalButcherCounts      map[string]int `json:"palButcherCounts"`
}

// ProgressionActivities describes the activities performed by the player.
type ProgressionActivities struct {
	CraftItemCounts         map[string]int `json:"craftItemCounts"`
	NormalDungeonClearCount int            `json:"normalDungeonClearCount"`
	FixedDungeonClearCount  int            `json:"fixedDungeonClearCount"`
	OilrigClearCount        int            `json:"oilrigClearCount"`
	PalRankUpCounts         map[string]int `json:"palRankUpCounts"`
	ArenaSoloClearCounts    map[string]int `json:"arenaSoloClearCounts"`
	NPCTalkCounts           map[string]int `json:"npcTalkCounts"`
	FishingCounts           map[string]int `json:"fishingCounts"`
	FoundTreasureCount      int            `json:"foundTreasureCount"`
	CampConqueredCount      int            `json:"campConqueredCount"`
	FirstFishingComplete    bool           `json:"firstFishingComplete"`
}

// PlayerProgressionData aggregates the complete progression of a player.
type PlayerProgressionData struct {
	Player     ProgressionPlayer     `json:"Player"`
	Currencies ProgressionCurrencies `json:"Currencies"`
	Bosses     ProgressionBosses     `json:"Bosses"`
	Captures   ProgressionCaptures   `json:"Captures"`
	Activities ProgressionActivities `json:"Activities"`
}

// PlayerProgressionMeta describes the progression returned by the API.
type PlayerProgressionMeta struct {
	PlayerUID string `json:"PlayerUID"`
	// Player is the player identifier supplied in the request path.
	Player string `json:"Player"`
}

// PlayerProgressionResponse aggregates the complete progression of a player.
type PlayerProgressionResponse struct {
	Meta        PlayerProgressionMeta `json:"Meta"`
	Progression PlayerProgressionData `json:"Progression"`
}

// GiveItem is the input for giving an item to a player.
type GiveItem struct {
	ItemID string `json:"ItemID"`
	Count  int    `json:"Count"`
}

// GivePal is the input for giving a pal to a player.
type GivePal struct {
	PalID string `json:"PalID"`
	Level int    `json:"Level"`
}

// GivePalEgg is the input for giving a pal egg to a player. Exactly one of
// PalID or PalTemplate must be set.
type GivePalEgg struct {
	EggID       string `json:"EggID"`
	PalID       string `json:"PalID,omitempty"`
	PalTemplate string `json:"PalTemplate,omitempty"`
	// Level is the level of the pal at birth.
	Level int `json:"Level,omitempty"`
}

// GiveProgressionRequest defines the progression fields to be granted.
type GiveProgressionRequest struct {
	EXP                     int `json:"EXP,omitempty"`
	TechnologyPoints        int `json:"TechnologyPoints,omitempty"`
	AncientTechnologyPoints int `json:"AncientTechnologyPoints,omitempty"`
	// Relics are the relic point amounts to grant keyed by relic type.
	Relics map[string]int `json:"Relics,omitempty"`
}

// GrantValues are the values granted by a grant endpoint. Only the fields
// documented for the called endpoint are populated.
type GrantValues struct {
	// EXP is the experience granted, on progression grants.
	EXP int `json:"EXP,omitempty"`
	// TechnologyPoints are the technology points granted, on progression grants.
	TechnologyPoints int `json:"TechnologyPoints,omitempty"`
	// AncientTechnologyPoints are the ancient technology points granted, on progression grants.
	AncientTechnologyPoints int `json:"AncientTechnologyPoints,omitempty"`
	// Relics are the relic point amounts granted by relic type, on progression grants.
	Relics map[string]int `json:"Relics,omitempty"`
	// Items is the number of item units granted, on item grants.
	Items int `json:"Items,omitempty"`
	// Pals is the number of Pals granted, on pal grants.
	Pals int `json:"Pals,omitempty"`
	// PalTemplates is the number of Pal templates granted, on pal template grants.
	PalTemplates int `json:"PalTemplates,omitempty"`
	// PalEggs is the number of Pal eggs granted, on pal egg grants.
	PalEggs int `json:"PalEggs,omitempty"`
}

// GrantTotals are the updated currency totals returned by a grant endpoint.
type GrantTotals struct {
	TechnologyPoints        int            `json:"TechnologyPoints,omitempty"`
	AncientTechnologyPoints int            `json:"AncientTechnologyPoints,omitempty"`
	Relics                  map[string]int `json:"Relics,omitempty"`
}

// GrantResult describes the result of a grant operation.
type GrantResult struct {
	Granted GrantValues `json:"Granted"`
	// Totals are the updated totals for granted currencies, when applicable.
	Totals GrantTotals `json:"Totals,omitempty"`
}

// LearnTechResponse describes the result of learning technologies.
type LearnTechResponse struct {
	UnlockedCount int      `json:"UnlockedCount"`
	Unlocked      []string `json:"Unlocked"`
	// Skipped are the technology IDs skipped because they were already unlocked.
	Skipped []string `json:"Skipped"`
}

// ForgottenTechs are the technology IDs removed by a forget request. All
// reports whether every unlocked technology was removed ("All").
type ForgottenTechs struct {
	IDs []string
	All bool
}

// UnmarshalJSON accepts a single technology ID, the string "All", or an array
// of technology IDs.
func (f *ForgottenTechs) UnmarshalJSON(data []byte) error {
	*f = ForgottenTechs{}
	var value string
	if err := json.Unmarshal(data, &value); err == nil {
		if strings.EqualFold(value, "All") {
			f.All = true
			return nil
		}
		if value != "" {
			f.IDs = []string{value}
		}
		return nil
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		return fmt.Errorf("forgotten must be a technology ID, %q, or an array: %w", "All", err)
	}
	f.IDs = ids
	return nil
}

// ForgetTechResponse describes the result of forgetting technologies.
type ForgetTechResponse struct {
	ForgottenCount int `json:"ForgottenCount"`
	// Forgotten are the removed technology IDs, or All when every unlocked
	// technology was removed.
	Forgotten ForgottenTechs `json:"Forgotten"`
	// Skipped are the technology IDs skipped because they were not unlocked.
	Skipped []string `json:"Skipped"`
}

// DeleteBaseCamp is the summary of a deleted base camp.
type DeleteBaseCamp struct {
	// ID is the base camp GUID.
	ID      string `json:"Id"`
	Summary string `json:"Summary"`
}

// DeleteBaseDeleted are the cleanup counts of a deleted base camp.
type DeleteBaseDeleted struct {
	BaseCampPals      int  `json:"BaseCampPals"`
	StorageContainers int  `json:"StorageContainers"`
	ItemStacks        int  `json:"ItemStacks"`
	ItemCount         int  `json:"ItemCount"`
	Buildings         int  `json:"Buildings"`
	DropItems         int  `json:"DropItems"`
	DefenseModels     int  `json:"DefenseModels"`
	OtherMapObjects   int  `json:"OtherMapObjects"`
	PalBox            bool `json:"PalBox"`
}

// DeleteBaseResponse describes the result of deleting a base camp.
type DeleteBaseResponse struct {
	BaseCamp DeleteBaseCamp    `json:"BaseCamp"`
	Deleted  DeleteBaseDeleted `json:"Deleted"`
	// Archive is the path to the generated audit archive.
	Archive string `json:"Archive"`
}

// SummonPalRequest is the body of a Pal summon request. Exactly one of PalID
// or PalTemplate must be provided. Coordinates are always sent; zero is a
// valid coordinate value.
type SummonPalRequest struct {
	PalID       string  `json:"PalID,omitempty"`
	PalTemplate string  `json:"PalTemplate,omitempty"`
	X           float64 `json:"X"`
	Y           float64 `json:"Y"`
	Z           float64 `json:"Z"`
	// Level is the level for PalID summons (server default: 1). Ignored for a
	// template.
	Level              int  `json:"Level,omitempty"`
	Uncapturable       bool `json:"Uncapturable,omitempty"`
	DisableAI          bool `json:"DisableAI,omitempty"`
	DisableDamageMeter bool `json:"DisableDamageMeter,omitempty"`
	// DisableStatuses are the status names to suppress.
	DisableStatuses []string `json:"DisableStatuses,omitempty"`
}

// SummonedPal describes a Pal spawned by a summon request.
type SummonedPal struct {
	// Type is the summoned entity type ("Pal").
	Type  string `json:"Type"`
	PalID string `json:"PalID"`
	// PalTemplate is the template filename, when a template was used.
	PalTemplate  string  `json:"PalTemplate"`
	Level        int     `json:"Level"`
	Uncapturable bool    `json:"Uncapturable"`
	DisableAI    bool    `json:"DisableAI"`
	DamageMeter  bool    `json:"DamageMeter"`
	X            float64 `json:"X"`
	Y            float64 `json:"Y"`
	Z            float64 `json:"Z"`
}

// SummonPalResponse describes the result of a Pal summon request.
type SummonPalResponse struct {
	Summoned SummonedPal `json:"Summoned"`
}

// SummonNPCRequest is the body of an NPC summon request. Coordinates are
// always sent; zero is a valid coordinate value.
type SummonNPCRequest struct {
	// NPCID is the required NPC ID or NPC character ID; it must not be blank.
	NPCID string  `json:"NPCID"`
	X     float64 `json:"X"`
	Y     float64 `json:"Y"`
	Z     float64 `json:"Z"`
	// Level is the NPC level (server default: 1).
	Level        int  `json:"Level,omitempty"`
	Uncapturable bool `json:"Uncapturable,omitempty"`
	DisableAI    bool `json:"DisableAI,omitempty"`
}

// SummonedNPC describes an NPC spawned by a summon request.
type SummonedNPC struct {
	// Type is the summoned entity type ("NPC").
	Type         string  `json:"Type"`
	NPCID        string  `json:"NPCID"`
	Level        int     `json:"Level"`
	Uncapturable bool    `json:"Uncapturable"`
	DisableAI    bool    `json:"DisableAI"`
	X            float64 `json:"X"`
	Y            float64 `json:"Y"`
	Z            float64 `json:"Z"`
}

// SummonNPCResponse describes the result of an NPC summon request.
type SummonNPCResponse struct {
	Summoned SummonedNPC `json:"Summoned"`
}

// BanRequest is the body of a player ban request.
type BanRequest struct {
	// Reason is the ban reason; an empty string omits the field.
	Reason string `json:"Reason,omitempty"`
	// IP indicates whether the ban should include the IP.
	IP bool `json:"IP,omitempty"`
}

// BanResponse describes the result of banning a player.
type BanResponse struct {
	Success  bool   `json:"Success"`
	UserId   string `json:"UserId"`
	IP       bool   `json:"IP"`
	BannedIP string `json:"BannedIP"`
	Kicked   int    `json:"Kicked"`
}

// UnbanRequest is the body of a player unban request.
type UnbanRequest struct {
	// Reason is the unban reason; an empty string omits the field.
	Reason string `json:"Reason,omitempty"`
}

// UnbanResponse describes the result of unbanning a player.
type UnbanResponse struct {
	Success bool   `json:"Success"`
	UserId  string `json:"UserId"`
}

// BanIPRequest is the body of an IP ban request.
type BanIPRequest struct {
	// Reason is the ban reason; an empty string omits the field.
	Reason string `json:"Reason,omitempty"`
	// UserId is the ID of the user associated with the IP.
	UserId string `json:"UserId,omitempty"`
}

// BanIPResponse describes the result of banning an IP.
type BanIPResponse struct {
	Success bool   `json:"Success"`
	IP      string `json:"IP"`
	UserId  string `json:"UserId"`
	Kicked  int    `json:"Kicked"`
}

// UnbanIPRequest is the body of an IP unban request.
type UnbanIPRequest struct {
	// Reason is the unban reason; an empty string omits the field.
	Reason string `json:"Reason,omitempty"`
}

// UnbanIPResponse describes the result of unbanning an IP.
type UnbanIPResponse struct {
	Success bool   `json:"Success"`
	IP      string `json:"IP"`
}

// KickRequest is the body of a player kick request.
type KickRequest struct {
	// Reason is the kick reason; an empty string omits the field.
	Reason string `json:"Reason,omitempty"`
}

// KickResponse describes the result of kicking a player.
type KickResponse struct {
	Success bool   `json:"Success"`
	UserId  string `json:"UserId"`
}

// BroadcastRequest is the body of a broadcast request.
type BroadcastRequest struct {
	Message string `json:"Message"`
}

// BroadcastResponse describes the result of a broadcast.
type BroadcastResponse struct {
	Success bool `json:"Success"`
}

// AlertRequest is the body of an alert request.
type AlertRequest struct {
	Message string `json:"Message"`
}

// AlertResponse describes the result of an alert.
type AlertResponse struct {
	Success bool `json:"Success"`
}

// ReloadConfigResponse describes the result of reloading the configuration.
type ReloadConfigResponse struct {
	Success bool `json:"Success"`
}

// SendPlayerMessageRequest is the body of a request to send a message to players.
// Exactly one of UserID or UserIDs must be set.
type SendPlayerMessageRequest struct {
	// SendType is the message send type, such as "PlayerChat",
	// "PlayerGlobalChat", "PlayerGuildChat", "PlayerLogNormal",
	// "PlayerLogImportant", or "PlayerLogVeryImportant".
	SendType string `json:"SendType"`
	Message  string `json:"Message"`
	// UserID is the ID of a single destination user; mutually exclusive with UserIDs.
	UserID string `json:"UserID,omitempty"`
	// UserIDs are the IDs of multiple destination users; mutually exclusive with UserID.
	UserIDs []string `json:"UserIDs,omitempty"`
}

// SendPlayerMessageResponse describes the result of sending a message.
type SendPlayerMessageResponse struct {
	Success   bool `json:"Success"`
	SentCount int  `json:"SentCount"`
}

// BanlistTimestamp describes UTC timestamp components of an action.
type BanlistTimestamp struct {
	// UTC is the Unix timestamp in seconds.
	UTC   int64 `json:"UTC"`
	Year  int   `json:"Year"`
	Month int   `json:"Month"`
	Day   int   `json:"Day"`
	Hour  int   `json:"Hour"`
	Min   int   `json:"Min"`
	Sec   int   `json:"Sec"`
	Msec  int   `json:"Msec"`
}

// BanlistIssuer describes the issuer of a ban or unban action.
type BanlistIssuer struct {
	// Type is the issuer type, such as rest, player, or system.
	Type string `json:"Type"`
	// NameValue is the issuer name, user ID, token, or type fallback.
	NameValue string `json:"NameValue"`
	// IP is the issuer IP address metadata.
	IP string `json:"IP"`
	// Reason is the reason recorded for the action.
	Reason string `json:"Reason"`
	// Timestamp is the UTC timestamp of the action.
	Timestamp BanlistTimestamp `json:"Timestamp"`
}

// BanlistUserEntry is a user ban entry of the ban list.
type BanlistUserEntry struct {
	UserId string `json:"UserId"`
	Active bool   `json:"Active"`
	// BannedBy is the issuer data for the ban action.
	BannedBy BanlistIssuer `json:"BannedBy"`
	// UnbannedBy is the issuer data for the unban action, when present.
	UnbannedBy *BanlistIssuer `json:"UnbannedBy,omitempty"`
}

// BanlistIPEntry is an IP ban entry of the ban list.
type BanlistIPEntry struct {
	IP     string `json:"IP"`
	Active bool   `json:"Active"`
	// BannedBy is the issuer data for the ban action.
	BannedBy BanlistIssuer `json:"BannedBy"`
	// UnbannedBy is the issuer data for the unban action, when present.
	UnbannedBy *BanlistIssuer `json:"UnbannedBy,omitempty"`
}

// BanlistData is the ban list content returned by the API.
type BanlistData struct {
	Version int `json:"Version"`
	// BannedMessage is the message shown to banned players.
	BannedMessage string `json:"BannedMessage"`
	// UserEntries are the user ban entries matching the applied filters.
	UserEntries []BanlistUserEntry `json:"UserEntries"`
	// IPEntries are the IP ban entries matching the applied filters.
	IPEntries []BanlistIPEntry `json:"IPEntries"`
}

// BanlistResponse wraps the ban list content returned by the API.
type BanlistResponse struct {
	Banlist BanlistData `json:"Banlist"`
}
