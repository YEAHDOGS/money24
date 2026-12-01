// The desktop client's own settings and its window. The client is only a window: it runs no services and
// keeps nothing running when it closes. Closing the window quits it. Minimizing follows the owner's choice
// in the account panel: to the taskbar as usual, or to the tray (tray.rs), where an icon stands in for the
// window until it is opened again. The choice lives in client.json in the app's config folder.

use std::fs;
use std::path::PathBuf;
use std::sync::Mutex;

use serde_json::{json, Value};
use tauri::{AppHandle, Manager, State, Window, WindowEvent};

use crate::tray;

const SETTINGS_FILE: &str = "client.json";
const KEY_MINIMIZE_TO_TRAY: &str = "minimize_to_tray";
// Minimizing to the taskbar is what every window does, so it is where a new install starts.
const DEFAULT_MINIMIZE_TO_TRAY: bool = false;

/// The client's settings, read once at launch and written each time one changes.
pub struct Settings(Mutex<Value>);

impl Settings {
    pub fn load(app: &AppHandle) -> Self {
        let saved = settings_path(app)
            .and_then(|path| fs::read(path).ok())
            .and_then(|raw| serde_json::from_slice(&raw).ok())
            .unwrap_or_else(|| json!({}));
        Self(Mutex::new(saved))
    }

    fn minimize_to_tray(&self) -> bool {
        let settings = self.0.lock().unwrap_or_else(|e| e.into_inner());
        settings[KEY_MINIMIZE_TO_TRAY]
            .as_bool()
            .unwrap_or(DEFAULT_MINIMIZE_TO_TRAY)
    }
}

fn settings_path(app: &AppHandle) -> Option<PathBuf> {
    Some(app.path().app_config_dir().ok()?.join(SETTINGS_FILE))
}

/// The main window minimized: to the tray when the owner chose it, otherwise left to the taskbar.
pub fn on_window_event(window: &Window, event: &WindowEvent) {
    if window.label() != crate::WINDOW_LABEL || !matches!(event, WindowEvent::Resized(_)) {
        return;
    }
    let app = window.app_handle();
    if !window.is_minimized().unwrap_or(false) || !app.state::<Settings>().minimize_to_tray() {
        return;
    }
    if let Err(err) = tray::show(app) {
        eprintln!("[money24] could not put the icon in the tray: {err}");
        return;
    }
    let _ = window.hide();
}

/// What the account panel shows under "Desktop app".
#[tauri::command]
pub fn client_settings(settings: State<Settings>) -> Value {
    json!({ KEY_MINIMIZE_TO_TRAY: settings.minimize_to_tray() })
}

/// The account panel's choice: minimize to the tray (true) or to the taskbar (false).
#[tauri::command]
pub fn set_minimize_to_tray(
    app: AppHandle,
    settings: State<Settings>,
    on: bool,
) -> Result<Value, String> {
    let path = settings_path(&app).ok_or("no config folder")?;
    let saved = {
        let mut current = settings.0.lock().unwrap_or_else(|e| e.into_inner());
        current[KEY_MINIMIZE_TO_TRAY] = Value::Bool(on);
        current.clone()
    };
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir).map_err(|e| e.to_string())?;
    }
    fs::write(&path, saved.to_string()).map_err(|e| e.to_string())?;
    Ok(json!({ KEY_MINIMIZE_TO_TRAY: on }))
}
