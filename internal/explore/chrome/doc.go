// Package chrome drives Chromium with chromedp for the explore module. A Browser opens one tab per
// role in its own browser context; a tab records the network requests, the uncaught JavaScript
// errors and the accessibility tree of every page, and turns them into an explore.Page.
//
// The browser runs where the Launcher puts it: ContainerLauncher starts the headless-shell image,
// pinned by digest, on the network of the sandbox and connects with the remote allocator, so the
// browser reaches the system by service name (production); LocalLauncher starts a local binary
// with the exec allocator and reaches the system on the host (tests). Tests choose it with the
// CAMTIDEV_TEST_CHROMIUM variable; CI leaves it unset and uses the container.
package chrome
