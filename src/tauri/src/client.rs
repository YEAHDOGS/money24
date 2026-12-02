// The desktop client's own settings and its window. The client is only a window: it runs no services and
// keeps nothing running when it closes. Closing the window quits it. Minimizing follows the owner's choice
// in the account panel: to the taskbar as usual, or to the tray (tray.rs), where an icon stands in for the
// window until it is opened again. The other setting is the server the window opens when none runs on this
// machine: the address of the Money 24 server on the owner's private network. Both live in client.json in
// the app's config folder, so no address is ever part of the app itself.

use std::fs;
use std::path::PathBuf;
use std::sync::Mutex;

use serde_json::{json, Value};
use tauri::ipc::CapabilityBuilder;
use tauri::{AppHandle, Manager, State, Url, Window, WindowEvent};

use crate::tray;

const SETTINGS_FILE: &str = "client.json";
const KEY_MINIMIZE_TO_TRAY: &str = "minimize_to_tray";
// Minimizing to the taskbar is what every window does, so it is where a new install starts.
const DEFAULT_MINIMIZE_TO_TRAY: bool = false;
const KEY_SERVER_URL: &str = "server_url";
// A server on another machine is only ever opened over HTTPS.
const SERVER_SCHEME: &str = "https";
const SERVER_NOT_HTTPS: &str = "The server address must start with https://";
// What the saved server's desk may ask this client: the same commands the desk on this machine may
// (capabilities/desktop.json), granted to that server's pages when the window opens them.
const SERVER_CAPABILITY: &str = "desktop-client-server";
const SERVER_PERMISSIONS: [&str; 3] = [
    "allow-client-settings",
    "allow-set-minimize-to-tray",
    "allow-set-server-url",
];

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

    /// The server the window opens when none runs on this machine: the saved address, when it is HTTPS.
    pub fn server_url(&self) -> Option<Url> {
        let settings = self.0.lock().unwrap_or_else(|e| e.into_inner());
        server_address(settings[KEY_SERVER_URL].as_str()?)
    }
}

fn settings_path(app: &AppHandle) -> Option<PathBuf> {
    Some(app.path().app_config_dir().ok()?.join(SETTINGS_FILE))
}

/// An HTTPS address with a host, or nothing.
fn server_address(text: &str) -> Option<Url> {
    let url = Url::parse(text.trim()).ok()?;
    (url.scheme() == SERVER_SCHEME && url.host_str().is_some()).then_some(url)
}

/// Lets the saved server's pages call the client's commands, as the desk on this machine may.
pub fn trust_server(app: &AppHandle, server: &Url) {
    let pages = format!("{}/*", server.origin().ascii_serialization());
    let mut capability = CapabilityBuilder::new(SERVER_CAPABILITY)
        .remote(pages)
        .window(crate::WINDOW_LABEL);
    for permission in SERVER_PERMISSIONS {
        capability = capability.permission(permission);
    }
    if let Err(err) = app.add_capability(capability) {
        eprintln!("[money24] the server's pages cannot change this app's settings: {err}");
    }
}

/// Writes the settings as they are now to client.json.
fn save(app: &AppHandle, settings: &Settings) -> Result<(), String> {
    let path = settings_path(app).ok_or("no config folder")?;
    let saved = settings.0.lock().unwrap_or_else(|e| e.into_inner()).clone();
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir).map_err(|e| e.to_string())?;
    }
    fs::write(&path, saved.to_string()).map_err(|e| e.to_string())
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
    let server = settings.server_url().map(String::from).unwrap_or_default();
    json!({ KEY_MINIMIZE_TO_TRAY: settings.minimize_to_tray(), KEY_SERVER_URL: server })
}

/// The account panel's choice: minimize to the tray (true) or to the taskbar (false).
#[tauri::command]
pub fn set_minimize_to_tray(
    app: AppHandle,
    settings: State<Settings>,
    on: bool,
) -> Result<Value, String> {
    settings.0.lock().unwrap_or_else(|e| e.into_inner())[KEY_MINIMIZE_TO_TRAY] = Value::Bool(on);
    save(&app, &settings)?;
    Ok(json!({ KEY_MINIMIZE_TO_TRAY: on }))
}

/// The account panel's server address: saved, and its pages trusted, so the window can go there at once.
/// An empty address forgets the server.
#[tauri::command]
pub fn set_server_url(
    app: AppHandle,
    settings: State<Settings>,
    url: String,
) -> Result<Value, String> {
    let server = match url.trim() {
        "" => None,
        text => Some(server_address(text).ok_or(SERVER_NOT_HTTPS)?),
    };
    let text = server.as_ref().map(Url::to_string).unwrap_or_default();
    settings.0.lock().unwrap_or_else(|e| e.into_inner())[KEY_SERVER_URL] =
        Value::String(text.clone());
    save(&app, &settings)?;
    if let Some(server) = &server {
        trust_server(&app, server);
    }
    Ok(json!({ KEY_SERVER_URL: text }))
}
