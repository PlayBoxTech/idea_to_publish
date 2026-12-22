//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// Enables or disables the native Edit items (menu.EditMenu(), found by
// their actions) from a bit mask: 1 undo, 2 redo, 4 cut, 8 copy, 16 paste,
// 32 select all. Wails' menus don't enable items themselves
// (autoenablesItems is off), so without this they are always on.
static void itpSetEditMenu(int mask) {
	dispatch_async(dispatch_get_main_queue(), ^{
		for (NSMenuItem *top in [[NSApp mainMenu] itemArray]) {
			for (NSMenuItem *it in [[top submenu] itemArray]) {
				SEL a = [it action];
				int bit = 0;
				if (a == @selector(undo:)) bit = 1;
				else if (a == @selector(redo:)) bit = 2;
				else if (a == @selector(cut:) || a == @selector(delete:)) bit = 4;
				else if (a == @selector(copy:)) bit = 8;
				else if (a == @selector(paste:) || a == @selector(pasteAsRichText:)) bit = 16;
				else if (a == @selector(selectAll:)) bit = 32;
				if (bit) [it setEnabled:(mask & bit) != 0];
			}
		}
	});
}
*/
import "C"

// setNativeEditMenu greys out macOS's native Edit items that can't be used
// now (can as SetEditState gets it; nil: all off). A greyed item's key
// (Cmd+C…) does nothing either, which is right: there is nothing to copy.
func setNativeEditMenu(can map[string]bool) {
	mask := 0
	for i, cmd := range []string{"undo", "redo", "cut", "copy", "paste", "selectAll"} {
		if can[cmd] {
			mask |= 1 << i
		}
	}
	C.itpSetEditMenu(C.int(mask))
}
