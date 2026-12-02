// The app's own commands, so capabilities/ can grant them: the server's desk is a remote page, and Tauri
// lets a remote page call a command only when a capability names both the page and the command.
const COMMANDS: &[&str] = &[
    "client_settings",
    "set_minimize_to_tray",
    "set_server_url",
    "mobile_lock_session",
    "mobile_unlock_session",
    "mobile_lock",
];

fn main() {
    tauri_build::try_build(
        tauri_build::Attributes::new()
            .app_manifest(tauri_build::AppManifest::new().commands(COMMANDS)),
    )
    .expect("failed to run the Tauri build script");
}
