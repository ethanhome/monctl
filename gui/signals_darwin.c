// Carbon hot keys: unlike an event tap they need no accessibility permission,
// and Cocoa's run loop, which Wails owns, already dispatches their events.
#include <Carbon/Carbon.h>
#include <dispatch/dispatch.h>

#include "_cgo_export.h"
#include "signals_darwin.h"

#define SIGNATURE 'mnct'
#define KEY_COUNT 3

// Index + 1 is the target slot; the keyboard firmware uses the same order.
static const UInt32 keyCodes[KEY_COUNT] = {kVK_F16, kVK_F17, kVK_F18};

// Only touched on the main thread.
static EventHotKeyRef keys[KEY_COUNT];
static EventHandlerRef handler;

static OSStatus onHotKey(EventHandlerCallRef next, EventRef event, void *data) {
    EventHotKeyID id;
    OSStatus err = GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID,
                                     NULL, sizeof(id), NULL, &id);
    if (err != noErr) return err;
    if (id.signature != SIGNATURE) return eventNotHandledErr;
    monctlSignalKeyPressed((int)id.id);
    return noErr;
}

// Releases whatever is held and returns the first error.
static OSStatus releaseKeys(void) {
    OSStatus first = noErr;
    for (int i = 0; i < KEY_COUNT; i++) {
        if (!keys[i]) continue;
        OSStatus err = UnregisterEventHotKey(keys[i]);
        if (first == noErr) first = err;
        keys[i] = NULL;
    }
    if (handler) {
        OSStatus err = RemoveEventHandler(handler);
        if (first == noErr) first = err;
        handler = NULL;
    }
    return first;
}

// Stops at the first failure, leaving the keys claimed so far to releaseKeys.
static OSStatus claimKeys(void) {
    const EventTypeSpec pressed = {kEventClassKeyboard, kEventHotKeyPressed};
    OSStatus err = InstallEventHandler(GetEventDispatcherTarget(), onHotKey, 1, &pressed, NULL, &handler);
    for (int i = 0; err == noErr && i < KEY_COUNT; i++) {
        const EventHotKeyID id = {SIGNATURE, (UInt32)(i + 1)};
        // Exclusive, so that a key another program holds is reported instead
        // of both programs reacting to it.
        err = RegisterEventHotKey(keyCodes[i], 0, id, GetEventDispatcherTarget(),
                                  kEventHotKeyExclusive, &keys[i]);
    }
    return err;
}

int32_t monctlClaimSignalKeys(void) {
    __block OSStatus err;
    dispatch_sync(dispatch_get_main_queue(), ^{ err = claimKeys(); });
    return err;
}

int32_t monctlReleaseSignalKeys(void) {
    __block OSStatus err;
    dispatch_sync(dispatch_get_main_queue(), ^{ err = releaseKeys(); });
    return err;
}
