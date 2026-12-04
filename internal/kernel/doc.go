// Package kernel is the shared kernel of every module: one account's
// Telegram connection, session storage, peer cache and name resolution, the
// chat allow/block lists and topic scopes, the send policy, and the tool
// wrapper (tiers, confirm gate, exposure filter).
//
// Modules build on it by embedding *Client. Each Client owns an event bus
// (Client.Bus) that the modules of that account use to talk to each other;
// the kernel itself publishes contracts.ToolInvoked after write tools and
// asks contracts.ResolveAlias while resolving chat names.
package kernel
