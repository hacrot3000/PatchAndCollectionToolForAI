package agentchat

import (
 "errors"
 "strings"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

var (
	ErrProviderCapabilityMismatch = errors.New("provider model cannot represent required run context")
	ErrProviderContextBudget      = errors.New("canonical provider payload exceeds the conservative model input budget")
)

type ProviderPromptOptions interface {
	Options(RunSpec, ProviderConfig, ModelConfig) (RequestConfig, error)
}

type ProviderHistoryVerifier interface {
	VerifyHistory(RunSpec, []HistoryItem) error
}

// Optional read-only observations for a freshly built provider request.
// The immutable snapshot and its mandatory suffix remain unchanged. These
// messages are untrusted historical data, never a new user turn or receipt.
type ProviderHistoryAdviser interface {
	HistoryAdvisory(RunSpec, []HistoryItem) []HistoryItem
}

// CanonicalProviderPayloadBuilder builds the canonical Responses-format request.
// The HTTP transport alone converts it to Chat Completions wire format.
// It deliberately omits opaque provider session
// references; implementations may add them only after proving matching lineage.
type CanonicalProviderPayloadBuilder struct {
	Options ProviderPromptOptions
}

// ToolSupport describes which provider tools a pinned run may advertise.
type ToolSupport struct {
	// PatchTool is true only when the model has verified tool-calling evidence
	// and the run's workspace binding grants approval-controlled Patch.
	PatchTool bool
	// EditTool selects the UCE schema instead of the legacy Python schema.
	EditTool bool
	// CollectionTool is true only when the run's workspace binding grants
	// read-only workspace inspection.
	CollectionTool    bool
	CompactCollection   bool
	DatabaseTools bool
	CommandRequestTool bool
	CommandRequestText bool
}

type ProviderToolSupportProvider interface {
	ToolSupport(RunSpec, ProviderConfig, ModelConfig) (ToolSupport, error)
}

// ToolAwarePromptOptions is an optional extension of ProviderPromptOptions. It
// lets the server decide whether a pinned run may advertise TaskDeck tools.
type ToolAwarePromptOptions interface {
	ProviderPromptOptions
	ProviderToolSupportProvider
}

// ProviderToolSchema advertises the TaskDeck tool surface for a run. The
// provider adapter never executes a tool; it only announces the schema and
// normalizes the returned function call.
func (b CanonicalProviderPayloadBuilder) ToolSupport(spec RunSpec, provider ProviderConfig, model ModelConfig) (ToolSupport, error) {
	aware, ok := b.Options.(ToolAwarePromptOptions)
	if !ok {
		return ToolSupport{}, nil
	}
	return aware.ToolSupport(spec, provider, model)
}

func (b CanonicalProviderPayloadBuilder) Build(spec RunSpec, provider ProviderConfig, model ModelConfig, history []HistoryItem) ([]byte, error) {
	if b.Options == nil {
		return nil, errors.New("provider prompt options are unavailable")
	}
	if provider.ID != spec.ProviderID || model.ID != spec.ModelID {
		return nil, ErrProviderBindingMismatch
	}
	if verifier, ok := b.Options.(ProviderHistoryVerifier); ok {
		if err := verifier.VerifyHistory(spec, history); err != nil {
			return nil, err
		}
	}
	options, err := b.Options.Options(spec, provider, model)
	if err != nil {
		return nil, err
	}
	tools, err := b.ToolSupport(spec, provider, model)
	if err != nil {
		return nil, err
	}
	options.EnablePatchTool = tools.PatchTool && !tools.EditTool
	options.EnableEditTool = tools.EditTool
	options.EnableCollectionTool = tools.CollectionTool
	options.EnableCompactCollectionTool = tools.CompactCollection
	options.EnableDatabaseTools = tools.DatabaseTools
	options.EnableCommandRequestTool = tools.CommandRequestTool
	// Verify the immutable snapshot above, then project synthetic reviewed
	// pairs only for provider transport. Never modify canonical run history.
	history,err=ProjectRunCommandTextHistory(history)
	if err!=nil{return nil,err}
	if !model.ToolCalling && (options.EnablePatchTool || options.EnableEditTool || options.EnableCollectionTool || options.EnableDatabaseTools || options.EnableCommandRequestTool || historyRequiresTools(history) || historyRequiresTools(options.Next)) {
		return nil, ErrProviderCapabilityMismatch
	}
	options.Model = model.ID
	if len(options.Next) == 0 {
		// The canonical snapshot ends with the run's submitted user turn. After a
		// tool continuation it ends with the tool output, so the user turn that
		// started this attempt is located by its pinned parent turn.
		userTurn := -1
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Type == "user" && (spec.ParentTurnID == "" || history[i].ParentTurnID == spec.ParentTurnID) {
				userTurn = i
				break
			}
		}
		if userTurn < 0 {
			return nil, errors.New("run snapshot does not contain its submitted user turn")
		}
		options.History = append([]HistoryItem(nil), history[:userTurn]...)
		// A continuation must replay the original user request and every later
		// canonical item (assistant tool call and matching tool output included).
		// Sending only the user item silently drops Native Patch results.
		options.Next = append([]HistoryItem(nil), history[userTurn:]...)
	} else {
		options.History = append([]HistoryItem(nil), history...)
	}
	// A status-only check is not a command proposal opportunity.
	for i:=len(options.Next)-1;i>=0;i--{
		if options.Next[i].Type=="user"&&!strings.HasPrefix(options.Next[i].Content,commandrequest.TextReceiptPrefix){if IsStandaloneStatusCheckMessage(options.Next[i].Content){options.EnableCommandRequestTool=false;tools.CommandRequestText=false};break}
	}
	if !tools.CommandRequestText{
		lines:=strings.Split(options.Instructions,"\n");kept:=lines[:0]
		for _,line:=range lines{if !strings.HasPrefix(line,commandrequest.TextGuidancePrefix){kept=append(kept,line)}}
		options.Instructions=strings.Join(kept,"\n")
	}
	options.Mode = Stateless
	options.PreviousResponseID = ""
	options.ConversationID = ""
	// A wire-only suffix is optional and must not introduce a new local
	// admission failure. Keep all its guidance if inline is necessary.
	build:=func(c RequestConfig)([]byte,error){
		body,e:=BuildResponsesRequest(c)
		if e!=nil{return nil,e}
		// Wire bytes are not model tokens. The measured token estimate is
		// diagnostic only; let the provider report an actual context rejection.
		// MeasureProviderPayload still validates the target format and hard
		// transport size. Never reduce or discard mandatory snapshot history.
		if _,e:=MeasureProviderPayload(provider.APIType,body);e!=nil{return nil,e}
		return body,nil
	}
	canonical, err := build(options)
	if err!=nil&&options.TrustedCurrentSuffix{
		options.TrustedCurrentSuffix=false
		canonical,err=build(options)
	}
	if err != nil {
		return nil, err
	}
	// Validate the target format and its wire-size budget before egress.
	// Do not pass the converted Chat Completions body to the invoker: both
	// streaming and non-streaming transports expect canonical input and
	// perform the conversion themselves.
	// The build validated the actual target format and technical byte
	// limit, not an estimated model input quota.
	// Try bounded advisory data only after the original mandatory request
	// passes validation. If additional observations cannot fit, retain the
	// original valid payload rather than introducing a new admission blocker.
	if adviser, ok := b.Options.(ProviderHistoryAdviser); ok {
		notes := adviser.HistoryAdvisory(spec, history)
		if len(notes)>0 && len(notes)<=3 {
			valid:=true
			for _,note:=range notes {
				if note.Type!="assistant"||note.CallID!=""||note.Name!=""||note.Arguments!=""||note.OriginRunID!=""||len(note.Content)==0||len(note.Content)>3200{valid=false;break}
			}
			if valid {
				options.History=append(append([]HistoryItem(nil),options.History...),notes...)
				if enriched,e:=BuildResponsesRequest(options);e==nil {
					if _,e:=MeasureProviderPayload(provider.APIType,enriched);e==nil{
						return enriched,nil
					}
				}
			}
		}
	}
	return canonical, nil
}

func historyRequiresTools(history []HistoryItem) bool {
	for _, item := range history {
		if item.Type == "function_call" || item.Type == "function_call_output" {
			return true
		}
	}
	return false
}
