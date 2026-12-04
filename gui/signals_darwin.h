#include <stdint.h>

// Both run on the main thread and wait for it, so they must be called from
// another thread while the Cocoa run loop is alive. They return an OSStatus.
// After a failed claim, call release to give back the keys already claimed.
int32_t monctlClaimSignalKeys(void);
int32_t monctlReleaseSignalKeys(void);
