// The client's tray icon. It exists only while the window is minimized to the tray (client.rs): a click
// brings the window back and the icon goes. Quit closes the client. Nothing of the client stays in the
// tray after it closes. The server has its own icon (scripts/tray.ps1).

use tauri::menu::{Menu, MenuEvent, MenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::AppHandle;

const TRAY_ID: &str = "money24-client";
const TIP: &str = "Money 24";
const MENU_OPEN: &str = "open";
const MENU_QUIT: &str = "quit";
const LABEL_OPEN: &str = "Open Money 24";
const LABEL_QUIT: &str = "Quit";
const QUIT_CODE: i32 = 0;

/// Puts the icon in the tray, once.
pub fn show(app: &AppHandle) -> tauri::Result<()> {
    if app.tray_by_id(TRAY_ID).is_some() {
        return Ok(());
    }
    let open = MenuItem::with_id(app, MENU_OPEN, LABEL_OPEN, true, None::<&str>)?;
    let quit = MenuItem::with_id(app, MENU_QUIT, LABEL_QUIT, true, None::<&str>)?;
    let menu = Menu::with_items(app, &[&open, &quit])?;
    let mut tray = TrayIconBuilder::with_id(TRAY_ID)
        .tooltip(TIP)
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(on_menu)
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                restore(tray.app_handle());
            }
        });
    if let Some(icon) = app.default_window_icon() {
        tray = tray.icon(icon.clone());
    }
    tray.build(app)?;
    Ok(())
}

/// Takes the icon out of the tray.
pub fn hide(app: &AppHandle) {
    let _ = app.remove_tray_by_id(TRAY_ID);
}

fn restore(app: &AppHandle) {
    if let Err(err) = crate::open_window(app) {
        eprintln!("[money24] could not open the window: {err}");
    }
}

fn on_menu(app: &AppHandle, event: MenuEvent) {
    match event.id.as_ref() {
        MENU_OPEN => restore(app),
        MENU_QUIT => app.exit(QUIT_CODE),
        _ => {}
    }
}
