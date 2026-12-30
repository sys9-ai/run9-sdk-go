package run9

import (
	"strings"
	"time"
)

// MembershipRole represents one organization membership role.
type MembershipRole string

// OrgKind represents one organization kind.
type OrgKind string

// ProjectRole represents one project membership role.
type ProjectRole string

// ProjectSecretScope represents where a secret is attached.
type ProjectSecretScope string

// Organization kinds returned by the control plane.
const (
	// OrgKindPersonal identifies one personal organization.
	OrgKindPersonal OrgKind = "personal"
	// OrgKindShared identifies one shared organization.
	OrgKindShared OrgKind = "shared"
)

// Secret scopes accepted by project and box secret APIs.
const (
	// ProjectSecretScopeProject attaches one secret to project scope.
	ProjectSecretScopeProject ProjectSecretScope = "project"
	// ProjectSecretScopeBox attaches one secret to one box.
	ProjectSecretScopeBox ProjectSecretScope = "box"
)

// InvitationState represents one invitation lifecycle state.
type InvitationState string

// BoxState represents the current box state.
type BoxState string

// BoxNetworkMode represents the requested networking mode for a box.
type BoxNetworkMode string

// Box network modes accepted by box create and update APIs.
const (
	// BoxNetworkModeNormal requests the default non-managed network path.
	BoxNetworkModeNormal BoxNetworkMode = "normal"
	// BoxNetworkModeManaged requests the managed network path.
	BoxNetworkModeManaged BoxNetworkMode = "managed"
)

// StorageGeneration identifies a Snap's storage format, inherited by its forks.
type StorageGeneration string

const (
	// StorageGeneration1 selects JuiceFS storage.
	StorageGeneration1 StorageGeneration = "gen1"
	// StorageGeneration2 selects block-backed ext4 storage.
	StorageGeneration2 StorageGeneration = "gen2"
)

// SnapState represents the current snap state.
type SnapState string

// CurrentSubscriptionView describes the caller's current subscription snapshot.
type CurrentSubscriptionView struct {
	Tier      string    `json:"tier"`
	StartDate time.Time `json:"start_date,omitempty"`
	EndDate   time.Time `json:"end_date,omitempty"`
}

// MeView describes one user account.
type MeView struct {
	UserID          string    `json:"user_id"`
	PrimaryEmail    string    `json:"primary_email"`
	DisplayName     string    `json:"display_name,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	IsSystemManager bool      `json:"is_system_manager"`
}

// OrgView describes one organization visible to the caller.
type OrgView struct {
	OrgID               string                  `json:"org_id"`
	OrgCID              string                  `json:"org_cid"`
	DisplayName         string                  `json:"display_name"`
	Kind                OrgKind                 `json:"kind"`
	Role                MembershipRole          `json:"role"`
	CreatedBy           string                  `json:"created_by"`
	CreatedAt           time.Time               `json:"created_at"`
	CurrentSubscription CurrentSubscriptionView `json:"current_subscription"`
}

// CurrentOrgIdentityView describes the current authenticated user and org.
type CurrentOrgIdentityView struct {
	User     MeView  `json:"user"`
	Org      OrgView `json:"org"`
	AuthKind string  `json:"auth_kind"`
}

// DeleteOrgResult describes the accepted result of deleting an organization.
type DeleteOrgResult struct {
	OrgID  string `json:"org_id"`
	Status string `json:"status"`
}

// MembershipView describes one organization member.
type MembershipView struct {
	OrgID        string         `json:"org_id"`
	UserID       string         `json:"user_id"`
	PrimaryEmail string         `json:"primary_email"`
	DisplayName  string         `json:"display_name,omitempty"`
	Role         MembershipRole `json:"role"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	LastLoginAt  time.Time      `json:"last_login_at,omitempty"`
}

// InvitationView describes one organization invitation.
type InvitationView struct {
	InvitationID string          `json:"invitation_id"`
	OrgID        string          `json:"org_id"`
	InviteeEmail string          `json:"invitee_email"`
	Role         MembershipRole  `json:"role"`
	InvitedBy    string          `json:"invited_by"`
	State        InvitationState `json:"state"`
	ExpiresAt    time.Time       `json:"expires_at"`
	AcceptedBy   string          `json:"accepted_by,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// DeleteInvitationResult describes the accepted result of revoking an invitation.
type DeleteInvitationResult struct {
	InvitationID string `json:"invitation_id"`
	Status       string `json:"status"`
}

// APIKeyView describes one API key without secret key material.
type APIKeyView struct {
	APIKeyID          string    `json:"api_key_id"`
	OrgID             string    `json:"org_id"`
	UserID            string    `json:"user_id"`
	OwnerPrimaryEmail string    `json:"owner_primary_email"`
	OwnerDisplayName  string    `json:"owner_display_name,omitempty"`
	Description       string    `json:"description,omitempty"`
	AK                string    `json:"ak"`
	DisplayPrefix     string    `json:"display_prefix"`
	DisplaySuffix     string    `json:"display_suffix"`
	CreatedAt         time.Time `json:"created_at"`
	ExpiresAt         time.Time `json:"expires_at,omitempty"`
	NoExpire          bool      `json:"no_expire"`
	// LastUsedAt is when this key last authenticated a request, accurate to
	// one minute. It is nil when the key has never been used.
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// CreatedAPIKeyView describes a newly created API key, including its secret key.
type CreatedAPIKeyView struct {
	APIKeyID          string    `json:"api_key_id"`
	OrgID             string    `json:"org_id"`
	UserID            string    `json:"user_id"`
	OwnerPrimaryEmail string    `json:"owner_primary_email"`
	OwnerDisplayName  string    `json:"owner_display_name,omitempty"`
	Description       string    `json:"description,omitempty"`
	AK                string    `json:"ak"`
	SK                string    `json:"sk"`
	DisplayPrefix     string    `json:"display_prefix"`
	DisplaySuffix     string    `json:"display_suffix"`
	CreatedAt         time.Time `json:"created_at"`
	ExpiresAt         time.Time `json:"expires_at,omitempty"`
	NoExpire          bool      `json:"no_expire"`
}

// SSHKeyView describes one SSH key on the caller's account.
type SSHKeyView struct {
	SSHKeyID    string     `json:"ssh_key_id"`
	Label       string     `json:"label"`
	Fingerprint string     `json:"fingerprint"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

// ProjectView describes one project visible to the caller.
type ProjectView struct {
	ProjectID   string `json:"project_id"`
	OrgID       string `json:"org_id"`
	ProjectCID  string `json:"project_cid"`
	DisplayName string `json:"display_name"`
	Description string `json:"description,omitempty"`
	// OutboundIPLabel is the Box label key whose values get separate outbound
	// IPs; empty means every Box in the project shares one.
	OutboundIPLabel string      `json:"outbound_ip_label,omitempty"`
	Role            ProjectRole `json:"role"`
	CreatedBy       string      `json:"created_by"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

// DeleteProjectResult describes the accepted result of deleting a project.
type DeleteProjectResult struct {
	ProjectID string `json:"project_id"`
	Status    string `json:"status"`
}

// ProjectMembershipView describes one project member.
type ProjectMembershipView struct {
	ProjectID    string      `json:"project_id"`
	UserID       string      `json:"user_id"`
	PrimaryEmail string      `json:"primary_email"`
	DisplayName  string      `json:"display_name,omitempty"`
	Role         ProjectRole `json:"role"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

// ProjectSecretView describes one secret attached to project or box scope.
type ProjectSecretView struct {
	SecretID         string             `json:"secret_id"`
	OrgID            string             `json:"org_id"`
	ProjectID        string             `json:"project_id"`
	Scope            ProjectSecretScope `json:"scope"`
	BoxID            string             `json:"box_id,omitempty"`
	Name             string             `json:"name,omitempty"`
	Placeholder      string             `json:"placeholder"`
	AllowedHosts     []string           `json:"allowed_hosts"`
	InjectHeaderName string             `json:"inject_header_name"`
	// BoxLabel is set when a project secret only applies to boxes carrying this label.
	BoxLabel  *BoxLabel `json:"box_label,omitempty"`
	CreatedBy string    `json:"created_by"`
	UpdatedBy string    `json:"updated_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BoxLabel is one exact box label match.
type BoxLabel struct {
	// Key is the box label key.
	Key string `json:"key"`
	// Value is the box label value that must match exactly.
	Value string `json:"value"`
}

// CreateProjectRequest creates a new project.
type CreateProjectRequest struct {
	// DisplayName is the human-readable project name.
	DisplayName string `json:"display_name"`
	// Description is optional free-form project text.
	Description string `json:"description,omitempty"`
}

// CreateProjectSecretRequest creates a new project or box secret.
type CreateProjectSecretRequest struct {
	// Name is an optional human-readable secret name.
	Name string `json:"name,omitempty"`
	// Value is the raw secret value to store.
	Value string `json:"value"`
	// Placeholder is the literal marker that managed egress will replace.
	Placeholder string `json:"placeholder"`
	// AllowedHosts lists the destination hosts where placeholder substitution is allowed.
	AllowedHosts []string `json:"allowed_hosts"`
	// InjectHeaderName selects which HTTP header names are eligible for substitution.
	InjectHeaderName string `json:"inject_header_name"`
	// BoxLabel limits a project secret to managed boxes carrying this label.
	// Nil applies it to every managed box in the project. Box secrets reject it.
	// It cannot be changed later.
	BoxLabel *BoxLabel `json:"box_label,omitempty"`
}

// UpdateProjectSecretRequest updates one existing project or box secret.
type UpdateProjectSecretRequest struct {
	// Name replaces the stored human-readable secret name when non-nil.
	Name *string `json:"name,omitempty"`
	// Value replaces the stored secret value when non-nil.
	Value *string `json:"value,omitempty"`
	// AllowedHosts replaces the full allowed-host set when non-nil.
	AllowedHosts *[]string `json:"allowed_hosts,omitempty"`
	// InjectHeaderName replaces the header selector when non-nil.
	InjectHeaderName *string `json:"inject_header_name,omitempty"`
}

// PrivateNetworkType names the kind of network a private network joins.
type PrivateNetworkType string

// Private network types accepted by CreatePrivateNetwork.
const (
	// PrivateNetworkTypeTailscale joins a Tailscale tailnet.
	PrivateNetworkTypeTailscale PrivateNetworkType = "tailscale"
	// PrivateNetworkTypeFeiLian joins a company's FeiLian (飞连) VPN once a
	// person approves its sign-in; see RequestPrivateNetworkSignIn.
	PrivateNetworkTypeFeiLian PrivateNetworkType = "feilian"
)

// PrivateNetworkState is the state of a private network's device.
type PrivateNetworkState string

// Private network states reported in PrivateNetworkStatusView.
const (
	// PrivateNetworkStateConnecting means the device has not joined yet, or
	// the gateway has not reported on it for more than three minutes.
	PrivateNetworkStateConnecting PrivateNetworkState = "connecting"
	// PrivateNetworkStateConnected means the device is in the tailnet.
	PrivateNetworkStateConnected PrivateNetworkState = "connected"
	// PrivateNetworkStateFailed means the device could not join; Message says why.
	PrivateNetworkStateFailed PrivateNetworkState = "failed"
	// PrivateNetworkStateNeedsSignIn means a FeiLian network has no sign-in it
	// can use. RequestPrivateNetworkSignIn starts one, whose approval link then
	// appears in PrivateNetworkStatusView.SignIn.
	PrivateNetworkStateNeedsSignIn PrivateNetworkState = "needs_sign_in"
)

// PrivateNetworkView describes one private network: a device run9 runs in the
// caller's network, through which matching managed Boxes reach private
// addresses and names. It never includes the OAuth client secret.
type PrivateNetworkView struct {
	PrivateNetworkID string `json:"private_network_id"`
	ProjectID        string `json:"project_id"`
	Name             string `json:"name"`
	// Hostname is the device name the network asks for in the tailnet.
	Hostname string             `json:"hostname"`
	Type     PrivateNetworkType `json:"type"`
	// Tailscale holds no tags for a FeiLian network.
	Tailscale PrivateNetworkTailscaleView `json:"tailscale"`
	// FeiLian is set for a FeiLian network.
	FeiLian *PrivateNetworkFeiLianView `json:"feilian,omitempty"`
	// BoxLabel is set when the network only applies to Boxes carrying this label.
	BoxLabel *BoxLabel `json:"box_label,omitempty"`
	// Priority picks the network a managed Box uses when several match it:
	// the highest wins, and ties go to the earliest created.
	Priority  int                      `json:"priority"`
	Status    PrivateNetworkStatusView `json:"status"`
	CreatedAt time.Time                `json:"created_at"`
	UpdatedAt time.Time                `json:"updated_at"`
}

// PrivateNetworkTailscaleView is the Tailscale configuration of a private
// network, without its write-only OAuth client secret.
type PrivateNetworkTailscaleView struct {
	// Tags are the device's tags.
	Tags []string `json:"tags"`
}

// PrivateNetworkFeiLianView is the FeiLian configuration of a private network.
type PrivateNetworkFeiLianView struct {
	// EnterpriseCode is the company code the FeiLian client asks for.
	EnterpriseCode string `json:"enterprise_code"`
	// Node is the name of the FeiLian node the network connects through;
	// empty lets FeiLian's first available node serve.
	Node string `json:"node"`
}

// PrivateNetworkSignIn is a FeiLian sign-in waiting for a person's approval.
type PrivateNetworkSignIn struct {
	// URL is opened in Feishu, or shown as a QR code to scan with it, to
	// approve the sign-in as the approving person's account.
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// PrivateNetworkStatusView is the latest report on a private network's device.
type PrivateNetworkStatusView struct {
	State PrivateNetworkState `json:"state"`
	// Message says why State is failed, or why a connecting network has not
	// connected yet while the gateway keeps trying.
	Message string `json:"message,omitempty"`
	// Hostname is the device's full name in the tailnet; it may carry a
	// suffix when the requested hostname was taken.
	Hostname string `json:"hostname,omitempty"`
	// DNSDomains are the domains whose names the network answers.
	DNSDomains []string `json:"dns_domains"`
	// Routes are the address ranges the network reaches.
	Routes []string `json:"routes"`
	// Nodes are the names of the nodes FeiLian last offered a FeiLian
	// network's device, in FeiLian's order; empty until the device first signs in.
	// run9 asks FeiLian again every few minutes while connected, as it does
	// for DNSDomains and Routes.
	Nodes []string `json:"nodes"`
	// Node is the name of the FeiLian node the device is connected through.
	Node string `json:"node,omitempty"`
	// SignIn is set while State is needs_sign_in and a requested FeiLian
	// sign-in is waiting for approval.
	SignIn *PrivateNetworkSignIn `json:"sign_in,omitempty"`
	// UpdatedAt is when the device was last reported on; nil before the first report.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// CreatePrivateNetworkRequest creates a private network.
type CreatePrivateNetworkRequest struct {
	// Name is unique in the project and cannot change: 1-63 lowercase letters,
	// digits or hyphens, starting and ending with a letter or digit.
	Name string `json:"name"`
	// Hostname is the device name in the tailnet, under the same rule as Name.
	// Empty uses Name.
	Hostname string             `json:"hostname,omitempty"`
	Type     PrivateNetworkType `json:"type"`
	// Tailscale configures the device when Type is PrivateNetworkTypeTailscale.
	Tailscale CreatePrivateNetworkTailscaleRequest `json:"tailscale"`
	// FeiLian configures the device when Type is PrivateNetworkTypeFeiLian.
	FeiLian *CreatePrivateNetworkFeiLianRequest `json:"feilian,omitempty"`
	// BoxLabel limits the network to managed Boxes carrying this label. Nil
	// applies it to every managed Box in the project. It cannot be changed later.
	BoxLabel *BoxLabel `json:"box_label,omitempty"`
	// Priority picks the network a managed Box uses when several match it:
	// the highest wins, and ties go to the earliest created. 0-1000, default
	// 0. Give a narrower network a higher priority to layer it over a broader
	// one. It cannot be changed later.
	Priority int `json:"priority,omitempty"`
}

// CreatePrivateNetworkTailscaleRequest is the Tailscale configuration of a new
// private network.
type CreatePrivateNetworkTailscaleRequest struct {
	// OAuthClientSecret is a "tskey-client-..." secret of an OAuth client with
	// Auth Keys write scope that may create devices with Tags. It is write-only.
	OAuthClientSecret string `json:"oauth_client_secret"`
	// Tags are the device's tags, at least one, each "tag:name".
	Tags []string `json:"tags"`
}

// CreatePrivateNetworkFeiLianRequest is the FeiLian configuration of a new
// private network.
type CreatePrivateNetworkFeiLianRequest struct {
	// EnterpriseCode is the company code the FeiLian client asks for, such as
	// "example-corp".
	EnterpriseCode string `json:"enterprise_code"`
	// Node is the name of the FeiLian node to connect through, one of
	// PrivateNetworkStatusView.Nodes. Empty lets FeiLian's first available
	// node serve.
	Node string `json:"node,omitempty"`
}

// UpdatePrivateNetworkRequest changes one private network. Changing Hostname,
// tags or the FeiLian node makes its device rejoin, dropping connections
// through it, a FeiLian device with its kept sign-in; changing only the
// secret keeps the device.
type UpdatePrivateNetworkRequest struct {
	// Hostname replaces the device name when non-nil.
	Hostname *string `json:"hostname,omitempty"`
	// Tailscale changes the set Tailscale fields when non-nil.
	Tailscale *UpdatePrivateNetworkTailscaleRequest `json:"tailscale,omitempty"`
	// FeiLian changes the set FeiLian fields when non-nil.
	FeiLian *UpdatePrivateNetworkFeiLianRequest `json:"feilian,omitempty"`
}

// UpdatePrivateNetworkFeiLianRequest changes the FeiLian configuration of a
// private network.
type UpdatePrivateNetworkFeiLianRequest struct {
	// Node replaces the FeiLian node when non-nil: the name of one of
	// PrivateNetworkStatusView.Nodes, or empty to let FeiLian's first
	// available node serve.
	Node *string `json:"node,omitempty"`
}

// UpdatePrivateNetworkTailscaleRequest changes the Tailscale configuration of
// a private network.
type UpdatePrivateNetworkTailscaleRequest struct {
	// OAuthClientSecret replaces the OAuth client secret when non-nil.
	OAuthClientSecret *string `json:"oauth_client_secret,omitempty"`
	// Tags replaces the full tag set when non-nil.
	Tags *[]string `json:"tags,omitempty"`
}

// ListBoxesRequest describes optional filters for ListBoxes.
type ListBoxesRequest struct {
	// Creator filters by the creator identifier.
	Creator string
	// Label filters by one label selector supported by the control plane.
	Label string
	// State filters by the current box state.
	State BoxState
}

// BoxView describes one box. FileAccessURL reads its filesystem without
// credentials, so only GetBox returns it; it expires one hour after that call.
// BoxFileSystem loads and renews it automatically.
type BoxView struct {
	// StorageGeneration identifies the root Snap's storage format.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	BoxID             string            `json:"box_id"`
	OrgID             string            `json:"org_id"`
	ProjectID         string            `json:"project_id"`
	Creator           string            `json:"creator"`
	CreatedAt         time.Time         `json:"created_at"`
	LastUsedAt        time.Time         `json:"last_used_at"`
	Description       string            `json:"description,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	State             BoxState          `json:"state"`
	Reason            string            `json:"reason,omitempty"`
	// BoxSnapID identifies this Box's writable Attached Snap, not its source.
	BoxSnapID string `json:"box_snap_id"`
	// BoxSnapRestoredFromCheckpointAt is the cut time of a recovered root disk.
	// Each Volume reports its own cut. Later writes may be missing.
	BoxSnapRestoredFromCheckpointAt *time.Time `json:"box_snap_restored_from_checkpoint_at,omitempty"`
	// Volumes lists the fixed Box-owned Snap mounts; empty means none.
	// It describes configuration, not whether a runtime is currently mounted.
	Volumes []VolumeView `json:"volumes,omitempty"`
	// EphemeralVolumes lists the Box's ephemeral volumes as they were given at
	// creation; empty means none. They have no Snap.
	EphemeralVolumes []EphemeralVolume `json:"ephemeral_volumes,omitempty"`
	// Storage is nil for a deleted Box, and for an older Box none of whose
	// disks Run9 has counted or measured yet.
	Storage                   *BoxStorage    `json:"storage,omitempty"`
	FileAccessURL             string         `json:"file_access_url,omitempty"`
	DesiredShape              string         `json:"desired_shape"`
	NetworkMode               BoxNetworkMode `json:"network_mode"`
	CurrentHostID             string         `json:"current_host_id,omitempty"`
	CurrentRuntimeShape       string         `json:"current_runtime_shape,omitempty"`
	CurrentRuntimeNetworkMode BoxNetworkMode `json:"current_runtime_network_mode,omitempty"`
	PendingShapeChange        bool           `json:"pending_shape_change"`
	PendingNetworkModeChange  bool           `json:"pending_network_mode_change"`
	// Interruptible says the box tolerates losing its host; see
	// [CreateBoxRequest.Interruptible]. A change applies from its next start.
	Interruptible bool `json:"interruptible"`
	// OutboundIPAffinity is the outbound IP pool slot the Box prefers over its
	// outbound IP group; nil when it has none. When the pool no longer has the
	// slot, the Box uses its group and OutboundIP shows that address.
	OutboundIPAffinity *int `json:"outbound_ip_affinity,omitempty"`
	// OutboundIP is the public address the Box reaches the internet from once
	// it next starts; empty when the deployment has no outbound IPs.
	OutboundIP string `json:"outbound_ip,omitempty"`
	// CurrentRuntimeOutboundIP is the address the running Box uses until it
	// stops.
	CurrentRuntimeOutboundIP string `json:"current_runtime_outbound_ip,omitempty"`
	// PendingOutboundIPChange reports that the Box moves from
	// CurrentRuntimeOutboundIP to OutboundIP when it next starts.
	PendingOutboundIPChange bool `json:"pending_outbound_ip_change"`
	// PrivateNetwork is the PrivateNetworkID of the private network the
	// running Box uses; empty when it is not running, uses none, or started
	// before private networks existed.
	PrivateNetwork string `json:"private_network,omitempty"`
	// CurrentRuntimeCPU is the CPU time of the Box's running VM instance. It
	// is nil when the Box has no running instance or its host cannot measure
	// it; nil never means zero.
	CurrentRuntimeCPU *BoxRuntimeCPU `json:"current_runtime_cpu,omitempty"`
	// ErrorSnapIDs lists this Box's own Snaps (BoxSnapID and Volume Snaps)
	// that are in error when State is error. A Box is in error only because
	// one of its Snaps is.
	ErrorSnapIDs []string `json:"error_snap_ids,omitempty"`
}

// BoxStorage is the data a Box keeps on its root filesystem and Volumes.
//
// Bytes counts what those disks wrote themselves and still read, plus what
// Forks taken from them received. Data inherited from the Box's source Snap is
// not counted: a new Box starts near zero however large its source is, and
// deleting inherited files does not lower it. While the Box runs, Bytes follows
// writes and deletions within about a minute; no stop is needed.
//
// It differs from [SnapSize], the filesystem usage a disk reports including
// inherited data, and from [SnapOwnedStorage], a periodic measurement of one
// Snap's stored objects.
type BoxStorage struct {
	Bytes uint64 `json:"bytes"`
}

// BoxRuntimeCPU is the CPU time a Box's running VM instance has used, measured
// by its host from outside the VM, so nothing inside the Box can change it.
//
// It counts the VM's whole host process, every vCPU and its devices, from when
// the instance became the Box's; a VM that was booted ahead of time does not
// carry its earlier boot. Between two views of the same InstanceID,
// the growth of UsageSeconds divided by the growth of MeasuredAt is how many
// CPUs the Box kept busy. A different InstanceID is a new instance whose usage
// started again from zero.
type BoxRuntimeCPU struct {
	// InstanceID identifies the VM instance. It changes whenever the Box gets
	// a new instance.
	InstanceID string `json:"instance_id"`
	// UsageSeconds is the cumulative CPU time in seconds, with microsecond
	// precision. It never decreases for one InstanceID.
	UsageSeconds float64 `json:"usage_seconds"`
	// MeasuredAt is when the host read UsageSeconds. Hosts read it every few
	// seconds, so consecutive views may repeat a measurement.
	MeasuredAt time.Time `json:"measured_at"`
}

// SnapView describes one snap. FileAccessURL reads a detached Snap's immutable
// filesystem or a Volume's own filesystem. The original root Attached Snap
// retains the owning Box's composed filesystem view. Like BoxView's, only the
// single read, GetSnap, returns the URL, and it expires one hour later;
// SnapFileSystem loads and renews it.
type SnapView struct {
	// StorageGeneration identifies this Snap's storage format.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	// Labels is mutable metadata belonging only to this Snap.
	Labels map[string]string `json:"labels,omitempty"`
	// PrewarmProfileID and PrewarmProfileName identify the profile blocking base deletion.
	PrewarmProfileID    string    `json:"prewarm_profile_id,omitempty"`
	PrewarmProfileName  string    `json:"prewarm_profile_name,omitempty"`
	SnapID              string    `json:"snap_id"`
	OrgID               string    `json:"org_id"`
	ProjectID           string    `json:"project_id"`
	Creator             string    `json:"creator"`
	CreatedAt           time.Time `json:"created_at"`
	LastUsedAt          time.Time `json:"last_used_at"`
	State               SnapState `json:"state"`
	InUseReason         string    `json:"inuse_reason,omitempty"`
	Reason              string    `json:"reason,omitempty"`
	ParentChain         []string  `json:"parent_chain,omitempty"`
	SourceImageRef      string    `json:"source_image_ref,omitempty"`
	SourceImageDigest   string    `json:"source_image_digest,omitempty"`
	SourceImagePlatform string    `json:"source_image_platform,omitempty"`
	Attached            bool      `json:"attached"`
	AttachedBoxID       string    `json:"attached_box_id,omitempty"`
	// MountPath is the fixed path in the owning Box; root is "/".
	// Detached Snaps omit it.
	MountPath     string            `json:"mount_path,omitempty"`
	FileAccessURL string            `json:"file_access_url,omitempty"`
	Size          *SnapSize         `json:"size,omitempty"`
	OwnedStorage  *SnapOwnedStorage `json:"owned_storage,omitempty"`
	// RestoredFromCheckpointAt is the cut time of the checkpoint used to recover this Snap.
	// Later source writes may be missing.
	RestoredFromCheckpointAt *time.Time `json:"restored_from_checkpoint_at,omitempty"`
}

// SnapTreeView describes the ancestry tree returned for one snap.
type SnapTreeView struct {
	Supported  bool               `json:"supported"`
	RootSnapID string             `json:"root_snap_id,omitempty"`
	Nodes      []SnapTreeNodeView `json:"nodes,omitempty"`
}

// SnapTreeNodeView describes one node inside a snap ancestry tree.
type SnapTreeNodeView struct {
	SnapID              string                   `json:"snap_id"`
	ParentSnapID        string                   `json:"parent_snap_id,omitempty"`
	Creator             string                   `json:"creator"`
	CreatorDisplayName  string                   `json:"creator_display_name,omitempty"`
	CreatorPrimaryEmail string                   `json:"creator_primary_email,omitempty"`
	CreatedAt           time.Time                `json:"created_at"`
	State               SnapState                `json:"state"`
	Reason              string                   `json:"reason,omitempty"`
	SourceImageRef      string                   `json:"source_image_ref,omitempty"`
	SourceImageDigest   string                   `json:"source_image_digest,omitempty"`
	SourceImagePlatform string                   `json:"source_image_platform,omitempty"`
	AttachedBox         *SnapTreeAttachedBoxView `json:"attached_box,omitempty"`
}

// SnapTreeAttachedBoxView describes the box attached to one snap tree node.
type SnapTreeAttachedBoxView struct {
	BoxID string `json:"box_id"`
	// MountPath identifies this Snap's mount in the Box, including "/" for root.
	MountPath    string   `json:"mount_path"`
	DesiredShape string   `json:"desired_shape"`
	State        BoxState `json:"state"`
}

// SnapSize is the cached filesystem usage measured for one snap.
type SnapSize struct {
	UsedBytes  uint64    `json:"used_bytes"`
	UsedInodes uint64    `json:"used_inodes"`
	MeasuredAt time.Time `json:"measured_at"`
}

// SnapOwnedStorage is the cached first-owner object storage attribution for one snap.
type SnapOwnedStorage struct {
	Bytes      uint64    `json:"bytes"`
	Objects    uint64    `json:"objects"`
	MeasuredAt time.Time `json:"measured_at"`
}

// RuntimeRequestView describes one asynchronous runtime request.
type RuntimeRequestView struct {
	RuntimeRequestID string `json:"runtime_request_id"`
	State            string `json:"state"`
	SessionID        string `json:"session_id,omitempty"`
	HostID           string `json:"host_id,omitempty"`
}

// ExecView describes one exec request and its current state.
type ExecView struct {
	ExecID         string     `json:"exec_id"`
	BoxID          string     `json:"box_id"`
	OrgID          string     `json:"org_id"`
	ProjectID      string     `json:"project_id"`
	Creator        string     `json:"creator"`
	AcceptedAt     time.Time  `json:"accepted_at"`
	Source         string     `json:"source"`
	CommandSummary string     `json:"command_summary"`
	ShapeSnapshot  string     `json:"shape_snapshot"`
	Mode           string     `json:"mode,omitempty"`
	State          string     `json:"state"`
	ExitCode       *int       `json:"exit_code,omitempty"`
	OutputSummary  string     `json:"output_summary,omitempty"`
	Reason         string     `json:"reason,omitempty"`
	HardDeadlineAt *time.Time `json:"hard_deadline_at,omitempty"`
	IdleDeadlineAt *time.Time `json:"idle_deadline_at,omitempty"`
	// IdleLeaseSeconds is how far each successful pull-output or write-stdin
	// moves a background exec's idle deadline. It is zero for foreground execs.
	IdleLeaseSeconds int64          `json:"idle_lease_seconds,omitempty"`
	StdinEnabled     bool           `json:"stdin_enabled,omitempty"`
	AttachURL        string         `json:"attach_url,omitempty"`
	Diagnostics      map[string]any `json:"diagnostics,omitempty"`
}

// ErrorSnapIDs names every Snap of the Box that kept this exec from starting
// because its storage is in error (failure code ErrorCodeSnapError). It is
// nil for any other outcome. The Box itself is then in error too.
func (v ExecView) ErrorSnapIDs() []string {
	if v.Diagnostics["failure_code"] != ErrorCodeSnapError {
		return nil
	}
	values, _ := v.Diagnostics["snap_ids"].([]any)
	ids := make([]string, 0, len(values))
	for _, value := range values {
		if id, ok := value.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// TerminalResult returns the normalized terminal outcome when this exec view is terminal.
func (v ExecView) TerminalResult() *ExecTerminalResult {
	state := strings.TrimSpace(v.State)
	switch state {
	case "succeeded":
		exitCode := 0
		if v.ExitCode != nil {
			exitCode = *v.ExitCode
		}
		return &ExecTerminalResult{
			Status:   ExecTerminalStatusExited,
			ExitCode: &exitCode,
		}
	case "failed":
		if v.ExitCode != nil {
			return &ExecTerminalResult{
				Status:   ExecTerminalStatusExited,
				ExitCode: cloneOptionalInt(v.ExitCode),
			}
		}
		if strings.TrimSpace(v.Reason) != "" {
			return &ExecTerminalResult{
				Status: ExecTerminalStatusError,
				Reason: v.Reason,
			}
		}
	case "cancelled":
		return &ExecTerminalResult{
			Status: ExecTerminalStatusCancelled,
			Reason: v.Reason,
		}
	case "error":
		return &ExecTerminalResult{
			Status:   ExecTerminalStatusError,
			ExitCode: cloneOptionalInt(v.ExitCode),
			Reason:   v.Reason,
		}
	}
	return nil
}

// SharedSnapLineView describes one shared snap in list results.
type SharedSnapLineView struct {
	OrgID                    string    `json:"org_id"`
	Name                     string    `json:"name"`
	LatestVersion            int       `json:"latest_version"`
	Publisher                string    `json:"publisher"`
	PublishedBy              string    `json:"published_by"`
	PublishedAt              time.Time `json:"published_at"`
	Description              string    `json:"description,omitempty"`
	SourceProjectID          string    `json:"source_project_id"`
	SourceProjectCID         string    `json:"source_project_cid"`
	SourceProjectDisplayName string    `json:"source_project_display_name"`
}

// SharedSnapVersionView describes one published shared snap version.
type SharedSnapVersionView struct {
	OrgID                    string    `json:"org_id"`
	Name                     string    `json:"name"`
	Version                  int       `json:"version"`
	Description              string    `json:"description,omitempty"`
	PublishedBy              string    `json:"published_by"`
	PublishedAt              time.Time `json:"published_at"`
	SourceProjectID          string    `json:"source_project_id"`
	SourceProjectCID         string    `json:"source_project_cid"`
	SourceProjectDisplayName string    `json:"source_project_display_name"`
}

// SharedSnapDetailView describes one shared snap and its version history.
type SharedSnapDetailView struct {
	OrgID         string                  `json:"org_id"`
	Name          string                  `json:"name"`
	LatestVersion int                     `json:"latest_version"`
	Publisher     string                  `json:"publisher"`
	Versions      []SharedSnapVersionView `json:"versions"`
}

// HostIssue describes one issue reported for a runtime host.
type HostIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HostView describes one runtime host assigned to an organization.
type HostView struct {
	HostID string `json:"host_id"`

	HostClass      string `json:"host_class,omitempty"`
	LifecycleState string `json:"lifecycle_state,omitempty"`
	InstanceID     string `json:"instance_id,omitempty"`
	OwnerOrgID     string `json:"owner_org_id,omitempty"`

	MachineID                 string `json:"machine_id,omitempty"`
	BootID                    string `json:"boot_id,omitempty"`
	Hostname                  string `json:"hostname,omitempty"`
	VmaVersion                string `json:"vma_version,omitempty"`
	ChVersion                 string `json:"ch_version,omitempty"`
	RtVersion                 string `json:"rt_version,omitempty"`
	ForegroundRelayConfigured bool   `json:"foreground_relay_configured,omitempty"`

	Connected       bool      `json:"connected"`
	Ready           bool      `json:"ready"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at,omitempty"`

	ActiveBoxes                                uint32 `json:"active_boxes"`
	ActiveExecs                                uint32 `json:"active_execs"`
	ActiveTransfers                            uint32 `json:"active_transfers"`
	ActiveBackgroundOwnerExecs                 uint32 `json:"active_background_owner_execs"`
	VMAServiceRestartPreservesBackgroundOwners bool   `json:"vma_service_restart_preserves_background_owners"`

	PlanningReservedCPUMillis   uint32 `json:"planning_reserved_cpu_millis"`
	PlanningReservedMemoryBytes uint64 `json:"planning_reserved_memory_bytes"`

	CPUTotalCores              float64 `json:"cpu_total_cores"`
	MemoryTotalBytes           uint64  `json:"memory_total_bytes"`
	CPUUsedCores               float64 `json:"cpu_used_cores"`
	MemoryUsedBytes            uint64  `json:"memory_used_bytes"`
	RuntimeReservedCPUMillis   uint32  `json:"runtime_reserved_cpu_millis"`
	RuntimeReservedMemoryBytes uint64  `json:"runtime_reserved_memory_bytes"`

	LastIssueSummary string      `json:"last_issue_summary,omitempty"`
	Issues           []HostIssue `json:"issues,omitempty"`
}

// OrgHostsView describes runtime host assignment for one organization.
type OrgHostsView struct {
	OrgID         string     `json:"org_id"`
	AssignedHosts int        `json:"assigned_hosts"`
	Hosts         []HostView `json:"hosts"`
}

// TTYSize describes terminal size in rows and columns.
type TTYSize struct {
	// Rows is the terminal height in character cells.
	Rows uint32 `json:"rows,omitempty"`
	// Cols is the terminal width in character cells.
	Cols uint32 `json:"cols,omitempty"`
}

// VolumeView describes a Box-owned writable Snap and its fixed mount.
// Stop preserves it; deleting the Box deletes it. ForkSnap saves an independent
// detached Snap while the Box is stopped and storage has settled.
type VolumeView struct {
	// StorageGeneration identifies this volume Snap's storage format.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	SnapID            string            `json:"snap_id"`
	MountPath         string            `json:"mount_path"`
	// RestoredFromCheckpointAt is the cut time of the checkpoint used to recover this Volume.
	// Later source writes may be missing.
	RestoredFromCheckpointAt *time.Time `json:"restored_from_checkpoint_at,omitempty"`
}

// VolumeConfig creates one independent Box-owned persistent Snap.
type VolumeConfig struct {
	// StorageGeneration selects the format of an empty volume, defaulting to Root's format.
	// A volume fork inherits its source and rejects a conflicting value.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	// SourceSnapID forks settled or healthy online storage into an independent volume.
	// One creation can use at most one online source Box; captures are per disk.
	// Omit for an empty volume; cannot be combined with InitialPermissions.
	SourceSnapID string `json:"source_snap_id,omitempty"`
	// MountPath is a fixed directory inside the Box.
	// Use a canonical absolute Linux path other than root, without a trailing
	// slash or dot components. The source directory must be absent or empty,
	// must not traverse symlinks, and must not overlap runtime-managed paths.
	// The mount is fixed at creation. Data survives Stop and runtime replacement,
	// is deleted with the Box, and is excluded from Root Snap forks along with
	// its mount configuration. The server validates the path and source contents.
	MountPath string `json:"mount_path"`
	// InitialPermissions applies only to the new volume's top directory.
	// Omit to keep default guest ownership and permissions. Later guest chmod
	// and chown persist; mounting or restarting never resets them.
	InitialPermissions *VolumeInitialPermissions `json:"initial_permissions,omitempty"`
}

// VolumeInitialPermissions sets guest ownership and mode of a new file system's
// top directory. A Volume gets them once, at creation.
// It does not resolve image user names or recursively change existing files.
type VolumeInitialPermissions struct {
	// UID is the guest owner, from 0 through 4294967294; zero means guest root.
	UID uint32 `json:"uid"`
	// GID is the guest group, from 0 through 4294967294; zero means guest root.
	GID uint32 `json:"gid"`
	// Mode is three or four octal digits, 0000 through 7777. Empty means 0755.
	Mode string `json:"mode,omitempty"`
}

// EphemeralVolume is a directory of a Box on the local disk of its host, for
// data that can be made again: caches and build output. It is never uploaded
// and has no Snap, so [BoxView.SnapIDAtMount] fails for it and no Fork includes
// it. The price of the Box's shape includes it.
//
// It is empty after every start of the Box. It is also empty after the Box
// moves to another host, which can happen at any time while commands run: a
// file, working directory or bind mount from before then returns I/O errors for
// good, access to a file mapped into memory can end the program with SIGBUS, and
// opening the path again reaches the empty volume. The executable
// /etc/run9_on_move.sh in the Box, if there is one, runs after each move.
type EphemeralVolume struct {
	// MountPath follows the rules of [VolumeConfig.MountPath]. It must not
	// overlap the mount path of a Volume or of another ephemeral volume.
	MountPath string `json:"mount_path"`
	// SizeGiB is the size in GiB, at least 1. All ephemeral volumes of a Box
	// together have at most twice the memory of its shape: 4 GiB for 1c2g.
	SizeGiB uint32 `json:"size_gib"`
	// InitialPermissions sets owner and mode of the top directory each time the
	// volume is made anew: at every start and after every move. Nil means guest
	// root and 0755.
	InitialPermissions *VolumeInitialPermissions `json:"initial_permissions,omitempty"`
}

// CreateBoxRequest creates a new box from an image or snap.
type CreateBoxRequest struct {
	// StorageGeneration selects the format of an image-backed Root. When empty, the
	// server uses gen2 if the region admits new Gen2 disks, otherwise gen1.
	// A Snap-backed Root inherits its source and rejects a conflicting value.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	// Volumes creates up to nine independent empty Volumes. Omit to create none.
	// Mount paths must not overlap, including ancestor/descendant paths.
	Volumes []VolumeConfig `json:"volumes,omitempty"`
	// EphemeralVolumes gives the Box directories that are empty after every start
	// and after a move to another host. Omit to create none. Volumes and
	// ephemeral volumes together are at most nine. They need a Generation 2 Root
	// and Generation 2 Volumes.
	EphemeralVolumes []EphemeralVolume `json:"ephemeral_volumes,omitempty"`
	// BoxID requests one specific box identifier. When empty, the control plane generates one.
	BoxID string `json:"box_id,omitempty"`
	// DesiredShape requests the compute shape for the box.
	DesiredShape string `json:"desired_shape,omitempty"`
	// NetworkMode requests the durable network mode for the box.
	NetworkMode BoxNetworkMode `json:"network_mode,omitempty"`
	// OutboundIPAffinity picks the outbound IP pool slot, counted from 0, whose
	// address the box uses, taking precedence over the project's outbound IP
	// label. Nil leaves the box to its outbound IP group. Slots are listed by
	// [Client.ListOutboundIPs].
	OutboundIPAffinity *int `json:"outbound_ip_affinity,omitempty"`
	// Description is optional free-form box text.
	Description string `json:"description,omitempty"`
	// Labels sets durable box labels.
	Labels map[string]string `json:"labels,omitempty"`
	// SourceSnapID creates the box from one existing snap when non-empty.
	SourceSnapID string `json:"source_snap_id,omitempty"`
	// SourceImageRef imports directly from one image reference when non-empty.
	SourceImageRef string `json:"source_image_ref,omitempty"`
	// RestoreFromCheckpoint copies the root or Volume sources that are in
	// error from their last durable checkpoint after Run9 verifies writer loss.
	// Changes after the selected checkpoint may be missing.
	// BoxView.BoxSnapRestoredFromCheckpointAt and
	// VolumeView.RestoredFromCheckpointAt say when it was saved. Healthy
	// sources are unaffected. Without it, sources in error are refused with
	// ErrorCodeSnapError. Set it only when the caller means to accept that loss.
	RestoreFromCheckpoint bool `json:"restore_from_checkpoint,omitempty"`
	// PreferSourceHost makes the new box's first start prefer the host of the
	// box that SourceSnapID is attached to: the host it runs on, or the host it
	// last ran on while it is stopped. That host already caches the data the
	// new box reads first. When the host is not ready or has no room, the
	// start is placed as usual; it never waits or fails for this. The request
	// is refused with HTTP 400 unless SourceSnapID is attached to a box.
	// Compare BoxView.CurrentHostID of both boxes to see where it started.
	PreferSourceHost bool `json:"prefer_source_host,omitempty"`
	// Interruptible says the box tolerates losing its host at any time. Run9
	// may then place it on cheaper hosts the cloud can reclaim, or on hosts
	// that carry only such boxes; it never uses a pre-started host, so a start
	// may wait about a minute for a host to launch. Where the region uses
	// neither, it has no effect. Losing its host is an ordinary host loss:
	// running execs end as error with failure code host_terminated, and the
	// box can start again. Set it only for boxes whose work can simply be
	// rerun.
	Interruptible bool `json:"interruptible,omitempty"`
}

// CreateBoxFromSharedSnapRequest creates a box from a published shared snap.
type CreateBoxFromSharedSnapRequest struct {
	// Volumes creates independent empty Volumes, not inherited from the shared
	// snap. Rules match CreateBoxRequest.Volumes, including latest versions.
	Volumes []VolumeConfig `json:"volumes,omitempty"`
	// EphemeralVolumes follows CreateBoxRequest.EphemeralVolumes. A shared snap
	// never includes any.
	EphemeralVolumes []EphemeralVolume `json:"ephemeral_volumes,omitempty"`
	// Version selects one published version. When nil, the latest version is used.
	Version *int `json:"version,omitempty"`
	// BoxID requests one specific box identifier. When empty, the control plane generates one.
	BoxID string `json:"box_id,omitempty"`
	// DesiredShape requests the compute shape for the box.
	DesiredShape string `json:"desired_shape,omitempty"`
	// NetworkMode requests the durable network mode for the box.
	NetworkMode BoxNetworkMode `json:"network_mode,omitempty"`
	// OutboundIPAffinity picks the outbound IP pool slot, counted from 0, whose
	// address the box uses, taking precedence over the project's outbound IP
	// label. Nil leaves the box to its outbound IP group. Slots are listed by
	// [Client.ListOutboundIPs].
	OutboundIPAffinity *int `json:"outbound_ip_affinity,omitempty"`
	// Description is optional free-form box text.
	Description string `json:"description,omitempty"`
	// Labels sets durable box labels.
	Labels map[string]string `json:"labels,omitempty"`
}

// ImportSnapRequest imports a snap from an image reference.
type ImportSnapRequest struct {
	// StorageGeneration selects the new Snap's format. When empty, the server uses
	// gen2 if the region admits new Gen2 disks, otherwise gen1.
	StorageGeneration StorageGeneration `json:"storage_generation,omitempty"`
	// ImageRef is the OCI-style image reference to import.
	ImageRef string `json:"image_ref"`
}

// ListSnapsRequest describes optional filters for ListSnaps.
type ListSnapsRequest struct {
	// Labels requires every exact key/value pair to match.
	Labels map[string]string
	// Attached selects attached Snaps (true) or detached Snaps (false).
	// Nil defaults to detached Snaps. Attached includes the original Attached
	// Snap and every Volume, with their owning Box and mount paths.
	Attached *bool
}

// UpdateMeRequest updates caller profile fields.
type UpdateMeRequest struct {
	// DisplayName replaces the current account display name when non-nil.
	DisplayName *string `json:"display_name,omitempty"`
}

// CreateSSHKeyRequest creates one account SSH key.
type CreateSSHKeyRequest struct {
	// Label is the human-readable SSH key label.
	Label string `json:"label"`
	// PublicKey is the authorized_keys-formatted SSH public key.
	PublicKey string `json:"public_key"`
}

// UpdateOrgRequest updates mutable organization fields.
type UpdateOrgRequest struct {
	// DisplayName replaces the current organization display name when non-nil.
	DisplayName *string `json:"display_name,omitempty"`
	// OrgCID replaces the durable organization CID when non-nil.
	OrgCID *string `json:"org_cid,omitempty"`
}

// UpdateMembershipRequest updates one organization membership.
type UpdateMembershipRequest struct {
	// Role is the desired organization role.
	Role MembershipRole `json:"role"`
}

// CreateInvitationRequest invites one user into an organization.
type CreateInvitationRequest struct {
	// InviteeEmail is the target email address.
	InviteeEmail string `json:"invitee_email"`
	// Role is the organization role to grant on acceptance.
	Role MembershipRole `json:"role"`
}

// CreateAPIKeyRequest creates one API key for the current organization.
type CreateAPIKeyRequest struct {
	// Description is optional operator-facing API key text.
	Description string `json:"description,omitempty"`
	// ExpiresAt requests one explicit expiry time when non-nil.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// NoExpire requests a non-expiring API key.
	NoExpire bool `json:"no_expire"`
}

// UpdateProjectRequest updates mutable project fields.
type UpdateProjectRequest struct {
	// DisplayName replaces the current project display name when non-nil.
	DisplayName *string `json:"display_name,omitempty"`
	// Description replaces the current project description when non-nil.
	Description *string `json:"description,omitempty"`
	// OutboundIPLabel replaces the project's outbound IP label when non-nil.
	// Each value of this Box label gets its own outbound IP while free
	// addresses remain; Boxes without it share one. An empty string makes
	// every Box share the project's address. Running Boxes change address
	// when they next start.
	OutboundIPLabel *string `json:"outbound_ip_label,omitempty"`
}

// UpdateProjectMembershipRequest updates one project membership.
type UpdateProjectMembershipRequest struct {
	// Role is the desired project role.
	Role ProjectRole `json:"role"`
}

// UpdateBoxRequest updates mutable box fields.
type UpdateBoxRequest struct {
	// Description replaces the durable box description when non-nil.
	Description *string `json:"description,omitempty"`
	// Labels replaces the full durable label map when non-nil.
	Labels *map[string]string `json:"labels,omitempty"`
	// DesiredShape replaces the durable target shape when non-nil.
	DesiredShape *string `json:"desired_shape,omitempty"`
	// NetworkMode replaces the durable network mode when non-nil.
	NetworkMode *BoxNetworkMode `json:"network_mode,omitempty"`
	// OutboundIPAffinity replaces the box's outbound IP pool slot from its
	// next start when non-nil; [ClearOutboundIPAffinity] removes it.
	OutboundIPAffinity *int `json:"outbound_ip_affinity,omitempty"`
	// Interruptible replaces [CreateBoxRequest.Interruptible] from the box's
	// next start when non-nil. A running box stays on its host.
	Interruptible *bool `json:"interruptible,omitempty"`
}

// BoxFileAccessRequest says what a URL from [Client.CreateBoxFileAccessURL]
// reads.
type BoxFileAccessRequest struct {
	// Folder is the absolute box directory the URL shows as its "/". Nothing
	// outside it can be read: ".." stops at the folder, and a symbolic link
	// resolves as if the folder were the root.
	Folder string
	// Deny lists paths below Folder, relative to it, that show in listings but
	// cannot be read, such as ".ssh" or ".config/gh". Reading or listing one, or
	// anything below it, fails, through a symbolic link elsewhere too, and an
	// archive leaves it out. One the box does not have is fine. Name real paths:
	// one that is a symbolic link closes only that link, and one that passes
	// through a symbolic link closes nothing.
	Deny []string
}

// ClearOutboundIPAffinity is the [UpdateBoxRequest.OutboundIPAffinity] value
// that removes a box's outbound IP affinity, returning it to its outbound IP
// group.
const ClearOutboundIPAffinity = -1

// PublishSharedSnapRequest publishes one snap into the shared snap catalog.
type PublishSharedSnapRequest struct {
	// Name is the shared snap catalog name.
	Name string `json:"name"`
	// Description is optional catalog text for this publication.
	Description string `json:"description,omitempty"`
	// SourceSnapID identifies the project-local snap to publish.
	SourceSnapID string `json:"source_snap_id"`
}

// CreateSnapFromSharedSnapRequest creates a new snap from a shared snap version.
type CreateSnapFromSharedSnapRequest struct {
	// Version selects one published version. When nil, the latest version is used.
	Version *int `json:"version,omitempty"`
}

// ExecRequest starts one foreground or background exec in a box.
type ExecRequest struct {
	// IdempotencyKey identifies one logical background exec creation. Reusing the key
	// with the same request returns the existing exec; reusing it with a different
	// request fails. StartBackgroundExec generates a key when this field is empty.
	IdempotencyKey string `json:"-"`
	// DeadlineAt requests a hard deadline. When nil, the target exec API applies its default.
	DeadlineAt *time.Time `json:"deadline_at,omitempty"`
	// Command is the argv array executed in the target box.
	Command []string `json:"command"`
	// EnvOverrides replaces or adds environment variables for this exec.
	EnvOverrides map[string]string `json:"env_overrides,omitempty"`
	// User selects the target user account inside the box when non-empty.
	User string `json:"user,omitempty"`
	// Workdir selects the target working directory when non-empty.
	Workdir string `json:"workdir,omitempty"`
	// StdinEnabled keeps stdin available for this exec when true.
	StdinEnabled bool `json:"stdin_enabled,omitempty"`
	// TTY requests one PTY-backed exec session.
	TTY bool `json:"tty,omitempty"`
	// TTYSize provides the initial PTY size when TTY is true.
	TTYSize *TTYSize `json:"tty_size,omitempty"`
	// IdleLease is for background execs only: each successful pull-output or
	// write-stdin moves the idle deadline this far ahead, never past the hard
	// deadline. The service accepts whole seconds from one minute to one hour;
	// zero selects one hour. Foreground exec calls reject a non-zero value.
	IdleLease time.Duration `json:"-"`
}

// ExecStreamEvent describes one event emitted by exec streaming APIs.
type ExecStreamEvent struct {
	// Type identifies the event kind. Common values include started, keepalive, stdout,
	// stderr, finalizing, exit, error, and cancelled.
	Type string `json:"type"`
	// ExecID carries the durable exec identifier on events that include it.
	ExecID string `json:"exec_id,omitempty"`
	// Data carries stdout or stderr bytes for stream output events.
	Data []byte `json:"data,omitempty"`
	// ExitCode is set on terminal exit events.
	ExitCode int32 `json:"exit_code,omitempty"`
	// FailureReason is set when the stream terminates with an error event.
	FailureReason string `json:"failure_reason,omitempty"`
	// CancelReason is set when the stream terminates with a cancelled event.
	CancelReason string `json:"cancel_reason,omitempty"`
	// CacheAccess reports JuiceFS cache and object-store deltas for this exec.
	CacheAccess *CacheAccessStats `json:"cache_access,omitempty"`
	// PrewarmProfileID identifies the profile selected for this exec.
	PrewarmProfileID string `json:"prewarm_profile_id,omitempty"`
	// PrewarmProfileName is the user-visible profile name selected for this exec.
	PrewarmProfileName string `json:"prewarm_profile_name,omitempty"`
	// PrewarmRecording describes the immutable artifact produced by a recording exec.
	PrewarmRecording *PrewarmRecordingResult `json:"prewarm_recording,omitempty"`
}

// CacheAccessStats reports per-exec JuiceFS access counter deltas.
type CacheAccessStats struct {
	PrivateCacheHits     uint64 `json:"private_cache_hits"`
	PrivateCacheHitBytes uint64 `json:"private_cache_hit_bytes"`
	PrewarmCacheHits     uint64 `json:"prewarm_cache_hits"`
	PrewarmCacheHitBytes uint64 `json:"prewarm_cache_hit_bytes"`
	PrewarmCacheMisses   uint64 `json:"prewarm_cache_misses"`
	PrewarmCacheErrors   uint64 `json:"prewarm_cache_errors"`
	ObjectGets           uint64 `json:"object_gets"`
	ObjectGetBytes       uint64 `json:"object_get_bytes"`
	UnavailableReason    string `json:"unavailable_reason,omitempty"`
}

// PrewarmRecordingResult describes the recorded artifact finalized after a workload exits or is cancelled.
type PrewarmRecordingResult struct {
	ProfileID  string `json:"profile_id"`
	Generation string `json:"generation"`
	SHA256     string `json:"sha256"`
	VolumeUUID string `json:"volume_uuid"`
	Blocks     uint64 `json:"blocks"`
	Bytes      uint64 `json:"bytes"`
	Error      string `json:"error,omitempty"`
}

// PrewarmProfileState identifies the recorded artifact lifecycle.
type PrewarmProfileState string

// PrewarmRecordingStopReasonMaxRuntime identifies a recording workload stopped by its configured limit.
const PrewarmRecordingStopReasonMaxRuntime = "prewarm_max_runtime_reached"

const (
	// PrewarmProfileStateRecording means the standard workload is still running.
	PrewarmProfileStateRecording PrewarmProfileState = "recording"
	// PrewarmProfileStateFinalizing means block collection and upload continue after workload cancellation.
	PrewarmProfileStateFinalizing PrewarmProfileState = "finalizing"
	// PrewarmProfileStateReady means the immutable artifact can be selected by new execs.
	PrewarmProfileStateReady PrewarmProfileState = "ready"
	// PrewarmProfileStateError means artifact finalization failed.
	PrewarmProfileStateError PrewarmProfileState = "error"
)

// PrewarmProfileHostView describes installation of a profile artifact on one target host.
type PrewarmProfileHostView struct {
	HostID      string                  `json:"host_id"`
	State       PrewarmProfileHostState `json:"state"`
	LastError   string                  `json:"last_error,omitempty"`
	InstalledAt *time.Time              `json:"installed_at,omitempty"`
}

// PrewarmProfileHostState describes installation of one artifact generation on a host.
type PrewarmProfileHostState string

const (
	// PrewarmProfileHostStatePending means the current artifact is not installed yet.
	PrewarmProfileHostStatePending PrewarmProfileHostState = "pending"
	// PrewarmProfileHostStateReady means the current artifact is installed and usable.
	PrewarmProfileHostStateReady PrewarmProfileHostState = "ready"
	// PrewarmProfileHostStateError means the latest installation attempt failed.
	PrewarmProfileHostStateError PrewarmProfileHostState = "error"
)

// PrewarmProfileView describes one exact-base recorded prewarm profile.
type PrewarmProfileView struct {
	// HostStatusError reports host discovery or distribution failure independently of saved state.
	HostStatusError     string                   `json:"host_status_error,omitempty"`
	ProfileID           string                   `json:"profile_id"`
	Name                string                   `json:"name"`
	OrgID               string                   `json:"org_id"`
	ProjectID           string                   `json:"project_id"`
	BaseSnapID          string                   `json:"base_snap_id"`
	State               PrewarmProfileState      `json:"state"`
	Enabled             bool                     `json:"enabled"`
	Workload            []string                 `json:"workload"`
	MaxRuntimeSeconds   uint64                   `json:"max_runtime_seconds"`
	RecordingStopReason string                   `json:"recording_stop_reason,omitempty"`
	ArtifactGeneration  string                   `json:"artifact_generation,omitempty"`
	ArtifactSHA256      string                   `json:"artifact_sha256,omitempty"`
	ArtifactBlocks      uint64                   `json:"artifact_blocks"`
	ArtifactBytes       uint64                   `json:"artifact_bytes"`
	RecordingExecID     string                   `json:"recording_exec_id,omitempty"`
	UseCount            uint64                   `json:"use_count"`
	LastUsedAt          *time.Time               `json:"last_used_at,omitempty"`
	LastError           string                   `json:"last_error,omitempty"`
	ReadyHosts          int                      `json:"ready_hosts"`
	TargetHosts         int                      `json:"target_hosts"`
	Hosts               []PrewarmProfileHostView `json:"hosts,omitempty"`
	CreatedAt           time.Time                `json:"created_at"`
	UpdatedAt           time.Time                `json:"updated_at"`
}

// RecordPrewarmProfileRequest starts one standard workload recording for an exact base snap.
type RecordPrewarmProfileRequest struct {
	Name       string   `json:"name"`
	BaseSnapID string   `json:"base_snap_id"`
	Command    []string `json:"command"`
	// MaxRuntime limits only the recorded workload. Zero uses the service default of one minute.
	MaxRuntime time.Duration `json:"-"`
}

// PrewarmRecordingStream identifies the new profile and exposes its live workload stream.
type PrewarmRecordingStream struct {
	ProfileID string
	ExecID    string
	Stream    *ExecStream
}

// ExecAttachInput describes one input message sent over exec attach.
type ExecAttachInput struct {
	// Type identifies the input frame kind. Supported values are stdin, close_stdin, and resize.
	Type string `json:"type"`
	// Data carries stdin bytes when Type is stdin.
	Data []byte `json:"data,omitempty"`
	// Rows carries the new terminal height when Type is resize.
	Rows uint32 `json:"rows,omitempty"`
	// Cols carries the new terminal width when Type is resize.
	Cols uint32 `json:"cols,omitempty"`
}

// PullBackgroundExecOutputRequest describes one pull-output request.
type PullBackgroundExecOutputRequest struct {
	// Cursor resumes from one previously returned cursor. Leave empty to read from the beginning once.
	Cursor string
	// Wait asks the service to short-poll before returning when the cursor is currently at the live tail.
	Wait time.Duration
}

// WriteBackgroundExecStdinRequest describes one background exec stdin write.
type WriteBackgroundExecStdinRequest struct {
	// Data is the raw stdin chunk to send in this request.
	Data []byte
	// CloseStdin requests EOF immediately after Data is written.
	CloseStdin bool
}

// BackgroundExecPullOutput describes one decoded background exec output window.
type BackgroundExecPullOutput struct {
	// Events carries the decoded output and terminal events returned by this poll.
	Events []BackgroundExecOutputEvent
	// NextCursor is the cursor to use on the next incremental poll.
	NextCursor string
	// State is the current durable exec state.
	State string
	// ExitCode is set after terminal exit when the exec produced one.
	ExitCode *int
	// Reason carries the durable terminal reason when one is available.
	Reason string
	// IdleDeadlineAt is the current idle lease deadline when the control plane reports it.
	IdleDeadlineAt *time.Time
}

// ForkSnapRequest supplies metadata for a new independent Snap.
type ForkSnapRequest struct {
	// Labels belongs only to the new Snap. Source labels are never inherited.
	Labels map[string]string `json:"labels,omitempty"`
	// RestoreFromCheckpoint has the meaning of
	// CreateBoxRequest.RestoreFromCheckpoint; SnapView.RestoredFromCheckpointAt
	// reports when the copied state was saved.
	RestoreFromCheckpoint bool `json:"restore_from_checkpoint,omitempty"`
}

// UpdateSnapRequest edits mutable Snap metadata, including on attached Snaps.
type UpdateSnapRequest struct {
	// Labels replaces all labels when non-nil. An empty map clears them.
	Labels *map[string]string `json:"labels,omitempty"`
}

// ListOutboundIPsRequest filters and pages the values of a project's outbound
// IP label.
type ListOutboundIPsRequest struct {
	// LabelValue keeps label values containing it, ignoring case.
	LabelValue string
	// Limit caps label values per page; zero uses the server default (50).
	Limit int
	// Cursor continues from a previous [ProjectOutboundIPs.NextCursor].
	Cursor string
}

// ProjectOutboundIPs lists the public addresses a project's Boxes reach the
// internet from. An address stays with its Boxes across starts and hosts;
// other projects may share it.
type ProjectOutboundIPs struct {
	// Available is false when the deployment has no outbound IPs; Boxes then
	// reach the internet from addresses Run9 does not fix.
	Available bool `json:"available"`
	// Slots is the size of the deployment's outbound IP pool: the valid
	// outbound IP affinity values are 0 to Slots-1.
	Slots int `json:"slots"`
	// Label is the project's outbound IP label; empty when every Box shares
	// one address.
	Label string `json:"label,omitempty"`
	// Addresses lists each address in use once, independent of paging.
	Addresses []OutboundIPAddress `json:"addresses"`
	// Groups pages the label's values; empty when Label is empty.
	Groups []OutboundIPGroup `json:"groups,omitempty"`
	// NextCursor continues to the next page; empty on the last one.
	NextCursor string `json:"next_cursor,omitempty"`
}

// OutboundIPAddress is one address a project's Boxes use.
type OutboundIPAddress struct {
	Address string `json:"address"`
	// Slot is the address's position in the deployment's outbound IP pool,
	// the value [CreateBoxRequest.OutboundIPAffinity] names.
	Slot int `json:"slot"`
	// LabelValues counts the label values assigned this address.
	LabelValues int `json:"label_values,omitempty"`
	// Unlabeled reports that Boxes in the project group use this address:
	// Boxes without the label, or every Box when the project has no label,
	// apart from Boxes using their outbound IP affinity.
	Unlabeled bool `json:"unlabeled,omitempty"`
	// AffinityBoxes counts the Boxes using this address through their
	// outbound IP affinity.
	AffinityBoxes int `json:"affinity_boxes,omitempty"`
}

// OutboundIPGroup is one label value and the address its Boxes use.
type OutboundIPGroup struct {
	// LabelValue is nil for Boxes without the label.
	LabelValue *string `json:"label_value,omitempty"`
	// Address is empty until one of the group's Boxes next starts.
	Address string `json:"address,omitempty"`
	// Boxes counts the project's Boxes in this group.
	Boxes int `json:"boxes"`
}
