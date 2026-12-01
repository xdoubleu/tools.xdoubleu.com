//go:build darwin && cgo

// AppKit status item for menubar_darwin.go. Built with -fobjc-arc; the strong
// statics below keep the status item and its menu alive across Go calls.
#import <Cocoa/Cocoa.h>

#include "menubar_darwin.h"

@interface FRAppDelegate : NSObject <NSApplicationDelegate, NSMenuDelegate>
@end

static FRAppDelegate *frDelegate;
static NSStatusItem *frStatusItem;
static NSMenuItem *frHeader;
static NSMenuItem *frStatus;
static NSMenuItem *frBeat;
static NSMenuItem *frUpdate;
static NSMenuItem *frToggle;
static NSMenuItem *frLogin;
static NSMenuItem *frJobs[FR_MAX_JOBS_CHOICES + 1];
static NSMenuItem *frModeOff;
static NSMenuItem *frModeClaude;
static NSMenuItem *frModeOpenCode;
static NSMenuItem *frPair;
static NSMenu *frReposMenu;
static NSMenuItem *frMCPSignIns[FR_MAX_MCP_SIGNINS];

// stringWithUTF8String: returns nil for NULL or invalid UTF-8, which AppKit
// setters reject.
static NSString *frString(const char *s) {
	NSString *str = s != NULL ? [NSString stringWithUTF8String:s] : nil;
	return str != nil ? str : @"";
}

@implementation FRAppDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
	// Accessory: no Dock icon or app-switcher entry, only the status item.
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	goAppDidFinishLaunching();

	// macOS can drop a status item across sleep/wake; rebuilding it is the
	// reliable fix.
	[[[NSWorkspace sharedWorkspace] notificationCenter]
	    addObserver:self
	       selector:@selector(systemDidWake:)
	           name:NSWorkspaceDidWakeNotification
	         object:nil];
}

- (void)systemDidWake:(NSNotification *)notification {
	goSystemDidWake();
}

- (void)menuAction:(NSMenuItem *)sender {
	goMenuAction((int)sender.tag);
}

// The status lines are refreshed each time the menu opens.
- (void)menuWillOpen:(NSMenu *)menu {
	goMenuWillOpen();
}

@end

bool frRunApp(void) {
	if (![NSThread isMainThread]) {
		return false;
	}

	@autoreleasepool {
		[NSApplication sharedApplication];
		// NSApp.delegate is weak; frDelegate holds it.
		frDelegate = [[FRAppDelegate alloc] init];
		NSApp.delegate = frDelegate;
		[NSApp run];
	}
	return true;
}

static NSMenuItem *frMenuItem(NSString *title, NSInteger action) {
	NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title
	                                              action:NULL
	                                       keyEquivalent:@""];
	if (action != 0) {
		item.target = frDelegate;
		item.action = @selector(menuAction:);
		item.tag = action;
	} else {
		item.enabled = NO;
	}
	return item;
}

void frBuildStatusItem(const void *icon, size_t iconLen, double iconSize) {
	@autoreleasepool {
		NSStatusBar *bar = [NSStatusBar systemStatusBar];
		if (frStatusItem != nil) {
			[bar removeStatusItem:frStatusItem];
		}
		frStatusItem = [bar statusItemWithLength:NSVariableStatusItemLength];

		NSImage *image = nil;
		if (icon != NULL && iconLen > 0) {
			image = [[NSImage alloc]
			    initWithData:[NSData dataWithBytes:icon length:iconLen]];
		}
		if (image != nil) {
			// Template: macOS tints it. The size stops a 2x PNG drawing at
			// pixel size.
			image.template = YES;
			image.size = NSMakeSize(iconSize, iconSize);
			frStatusItem.button.image = image;
		} else {
			frStatusItem.button.title = @"Runner";
		}

		NSMenu *menu = [[NSMenu alloc] init];
		// Enabled state is set explicitly per item.
		menu.autoenablesItems = NO;
		menu.delegate = frDelegate;

		frHeader = frMenuItem(@"Factory Runner", 0);
		frStatus = frMenuItem(@"", 0);
		frBeat = frMenuItem(@"", 0);
		frUpdate = frMenuItem(@"", 0);
		[menu addItem:frHeader];
		[menu addItem:frStatus];
		[menu addItem:frBeat];
		[menu addItem:frUpdate];
		[menu addItem:[NSMenuItem separatorItem]];

		frToggle = frMenuItem(@"Stop runner", FRActionToggleRunner);
		[menu addItem:frToggle];
		[menu addItem:frMenuItem(@"Check for updates", FRActionCheckUpdates)];
		[menu addItem:[NSMenuItem separatorItem]];

		NSMenuItem *jobs = frMenuItem(@"Jobs at once", 0);
		jobs.enabled = YES;
		NSMenu *jobsMenu = [[NSMenu alloc] init];
		jobsMenu.autoenablesItems = NO;
		for (int n = 1; n <= FR_MAX_JOBS_CHOICES; n++) {
			frJobs[n] = frMenuItem([NSString stringWithFormat:@"%d", n],
			                       FRActionMaxJobs + n);
			[jobsMenu addItem:frJobs[n]];
		}
		jobs.submenu = jobsMenu;
		[menu addItem:jobs];

		NSMenuItem *mode = frMenuItem(@"Mode", 0);
		mode.enabled = YES;
		NSMenu *modeMenu = [[NSMenu alloc] init];
		modeMenu.autoenablesItems = NO;
		frModeOff = frMenuItem(@"Off", FRActionModeOff);
		frModeClaude = frMenuItem(@"Claude", FRActionModeClaude);
		frModeOpenCode = frMenuItem(@"OpenCode", FRActionModeOpenCode);
		[modeMenu addItem:frModeOff];
		[modeMenu addItem:frModeClaude];
		[modeMenu addItem:frModeOpenCode];
		mode.submenu = modeMenu;
		[menu addItem:mode];

		NSMenuItem *repos = frMenuItem(@"Repos", 0);
		repos.enabled = YES;
		frReposMenu = [[NSMenu alloc] init];
		frReposMenu.autoenablesItems = NO;
		[frReposMenu addItem:frMenuItem(@"Add…", FRActionAddRepo)];
		repos.submenu = frReposMenu;
		[menu addItem:repos];

		frPair = frMenuItem(@"Pair…", FRActionPair);
		[menu addItem:frPair];

		for (int i = 0; i < FR_MAX_MCP_SIGNINS; i++) {
			frMCPSignIns[i] = frMenuItem(@"Sign in", FRActionSignInMCP + i);
			frMCPSignIns[i].hidden = YES;
			[menu addItem:frMCPSignIns[i]];
		}

		frLogin = frMenuItem(@"Start at Login", FRActionToggleLogin);
		[menu addItem:frLogin];
		[menu addItem:[NSMenuItem separatorItem]];

		// Quit unloads the LaunchAgent (see goMenuAction); a plain terminate:
		// would have launchd start the runner again.
		NSMenuItem *quit = frMenuItem(@"Quit", FRActionQuit);
		quit.keyEquivalent = @"q";
		[menu addItem:quit];

		frStatusItem.menu = menu;
	}
}

void frSetMenu(const char *header, const char *status, const char *beat,
               const char *update, bool stopped, bool loginOn, int maxJobs,
               bool modeClaude, bool modeOpenCode, bool unpaired) {
	@autoreleasepool {
		frHeader.title = frString(header);
		frStatus.title = frString(status);
		frBeat.title = frString(beat);
		frUpdate.title = frString(update);
		frToggle.title = stopped ? @"Start runner" : @"Stop runner";
		for (int n = 1; n <= FR_MAX_JOBS_CHOICES; n++) {
			frJobs[n].state =
			    n == maxJobs ? NSControlStateValueOn : NSControlStateValueOff;
		}
		frModeOff.state = (!modeClaude && !modeOpenCode)
		    ? NSControlStateValueOn : NSControlStateValueOff;
		frModeClaude.state =
		    modeClaude ? NSControlStateValueOn : NSControlStateValueOff;
		frModeOpenCode.state =
		    modeOpenCode ? NSControlStateValueOn : NSControlStateValueOff;
		frPair.hidden = !unpaired;
		frLogin.state = loginOn ? NSControlStateValueOn : NSControlStateValueOff;
	}
}

void frSetRepos(const char *const *repos, int n) {
	@autoreleasepool {
		// Keep the leading Add… item; the rest are per-repo Remove items.
		while (frReposMenu.numberOfItems > 1) {
			[frReposMenu removeItemAtIndex:1];
		}
		for (int i = 0; i < n; i++) {
			NSString *title =
			    [NSString stringWithFormat:@"Remove %@", frString(repos[i])];
			[frReposMenu addItem:frMenuItem(title, FRActionRemoveRepo + i)];
		}
	}
}

void frSetMCPSignIns(const char *const *names, int n) {
	@autoreleasepool {
		for (int i = 0; i < FR_MAX_MCP_SIGNINS; i++) {
			frMCPSignIns[i].hidden = i >= n;
			if (i < n) {
				frMCPSignIns[i].title =
				    [NSString stringWithFormat:@"Sign in to %@", frString(names[i])];
			}
		}
	}
}

char *frPrompt(const char *title, const char *message, const char *initial) {
	@autoreleasepool {
		[NSApp activateIgnoringOtherApps:YES];
		NSAlert *alert = [[NSAlert alloc] init];
		alert.messageText = frString(title);
		alert.informativeText = frString(message);
		[alert addButtonWithTitle:@"OK"];
		[alert addButtonWithTitle:@"Cancel"];
		NSTextField *field =
		    [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 280, 24)];
		field.stringValue = frString(initial);
		alert.accessoryView = field;
		alert.window.initialFirstResponder = field;
		if ([alert runModal] != NSAlertFirstButtonReturn) {
			return NULL;
		}
		return strdup(field.stringValue.UTF8String);
	}
}

// frTerminate ends [NSApp run] without exiting the process, so runMenu can
// return the work's error.
void frTerminate(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp stop:nil];
		// stop: only takes effect after the next event.
		NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
		                                   location:NSZeroPoint
		                              modifierFlags:0
		                                  timestamp:0
		                               windowNumber:0
		                                    context:nil
		                                    subtype:0
		                                      data1:0
		                                      data2:0];
		[NSApp postEvent:wake atStart:YES];
	});
}
