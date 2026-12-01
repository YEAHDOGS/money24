// Money 24 app shell, shared by desktop and Android.
// Desktop: the client, a window into the Money 24 server and nothing more. It starts no services, has no
// tray icon of its own and quits when its window closes. Minimizing goes to the taskbar, or to the tray
// when the owner chose that in the account panel (client.rs, tray.rs). The window shows the server's desk,
// so it always has the pages of the release the server runs: the one on this machine when there is one,
// otherwise the server online, behind Cloudflare Access (its email PIN signs in inside the window).
// A second launch brings this window forward.
// Android: the window opens Home, which talks to your runner (VPS or home PC) at the URL saved in the
// Runner settings on the Plays page; Home links there while it is offline.

use tauri::{AppHandle, Url, WebviewUrl, WebviewWindowBuilder, Wry};
use tauri_plugin_opener::OpenerExt;

#[cfg(desktop)]
mod client;
#[cfg(desktop)]
mod local_http;
#[cfg(mobile)]
mod mobile_lock;
#[cfg(desktop)]
mod tray;

#[cfg(desktop)]
use tauri::{window::Color, Manager};

const WINDOW_LABEL: &str = "main";
#[cfg(desktop)]
const WINDOW_TITLE: &str = "Money 24";
// Every shell opens on Home: open positions first, then the account and the news.
const START_PAGE: &str = "home.html";
// The desk the server's runner serves, rebuilt with each release: the page checked first, then the address.
#[cfg(desktop)]
const RUNNER_PORT: u16 = 8025;
#[cfg(desktop)]
const RUNNER_DESK_PAGE: &str = "/desk/home.html";
#[cfg(desktop)]
const RUNNER_DESK_URL: &str = "http://127.0.0.1:8025/desk/";
// The server online, through the tunnel (docs/SERVER.md), for when it runs on another machine.
#[cfg(desktop)]
const ONLINE_DESK_URL: &str = "https://money24.dogs.red/desk/";
#[cfg(desktop)]
const WINDOW_SIZE: (f64, f64) = (1280.0, 800.0);
#[cfg(desktop)]
const WINDOW_MIN_SIZE: (f64, f64) = (320.0, 320.0);
// Matches --color-app in src/styles/theme.css, so a window never flashes white while loading.
#[cfg(desktop)]
const WINDOW_BACKGROUND: Color = Color(5, 5, 8, 255);
// Hosts the windows may load: the app, the server here and online, and Cloudflare Access's sign-in in front
// of it. Every other link opens in the system browser.
const APP_HOSTS: [&str; 4] = [
    "tauri.localhost",
    "localhost",
    "127.0.0.1",
    "money24.dogs.red",
];
const SIGN_IN_HOST_SUFFIX: &str = ".cloudflareaccess.com";
const APP_SCHEME: &str = "tauri";

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let builder = tauri::Builder::default();
    // Single instance: a second launch (the Start menu, the server tray's "Open the desk") brings this
    // window forward, out of the tray if it is there, instead of opening a second one.
    #[cfg(desktop)]
    let builder = builder.plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
        if let Err(err) = open_window(app) {
            eprintln!("[money24] could not open the window: {err}");
        }
    }));
    let builder = builder.plugin(tauri_plugin_opener::init());
    #[cfg(mobile)]
    let builder = builder
        .manage(mobile_lock::MobileLock::default())
        .invoke_handler(tauri::generate_handler![
            mobile_lock::mobile_lock_session,
            mobile_lock::mobile_unlock_session,
            mobile_lock::mobile_lock
        ])
        .on_window_event(mobile_lock::on_window_event);
    #[cfg(desktop)]
    let builder = builder
        .invoke_handler(tauri::generate_handler![
            client::client_settings,
            client::set_minimize_to_tray
        ])
        .on_window_event(client::on_window_event);
    builder
        .setup(|app| {
            #[cfg(desktop)]
            {
                app.manage(client::Settings::load(app.handle()));
                open_window(app.handle())?;
            }
            #[cfg(mobile)]
            app_window(
                app.handle(),
                WINDOW_LABEL,
                WebviewUrl::App(START_PAGE.into()),
            )
            .build()?;
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("Money 24 failed to start");
}

fn is_app_url(url: &Url) -> bool {
    url.scheme() == APP_SCHEME
        || url
            .host_str()
            .is_some_and(|host| APP_HOSTS.contains(&host) || host.ends_with(SIGN_IN_HOST_SUFFIX))
}

/// A window that keeps the app's pages in it and sends every link that leaves them (headlines,
/// posts) to the system browser.
fn app_window<'a>(
    app: &'a AppHandle,
    label: &str,
    url: WebviewUrl,
) -> WebviewWindowBuilder<'a, Wry, AppHandle> {
    let handle = app.clone();
    let builder = WebviewWindowBuilder::new(app, label, url);
    #[cfg(mobile)]
    let builder = builder
        .initialization_script(mobile_lock::INIT_SCRIPT)
        .content_protected(true);
    builder.on_navigation(move |url| {
        if is_app_url(url) {
            return true;
        }
        let _ = handle.opener().open_url(url.as_str(), None::<&str>);
        false
    })
}

/// Opens the main window, or brings it back from the taskbar or the tray. It shows the desk of the
/// server on this machine, or of the server online when none runs here.
#[cfg(desktop)]
pub(crate) fn open_window(app: &AppHandle) -> tauri::Result<()> {
    tray::hide(app);
    if let Some(window) = app.get_webview_window(WINDOW_LABEL) {
        window.show()?;
        window.unminimize()?;
        return window.set_focus();
    }
    let served = local_http::get(RUNNER_PORT, RUNNER_DESK_PAGE).is_some();
    let desk = if served {
        RUNNER_DESK_URL
    } else {
        ONLINE_DESK_URL
    };
    let url = match desk.parse() {
        Ok(desk) => WebviewUrl::External(desk),
        Err(_) => WebviewUrl::App(START_PAGE.into()),
    };
    app_window(app, WINDOW_LABEL, url)
        .title(WINDOW_TITLE)
        .inner_size(WINDOW_SIZE.0, WINDOW_SIZE.1)
        .min_inner_size(WINDOW_MIN_SIZE.0, WINDOW_MIN_SIZE.1)
        .background_color(WINDOW_BACKGROUND)
        .build()?;
    Ok(())
}
