// A tiny GET to see whether the server on this machine serves the desk, standard library only: one HTTP/1.0
// request per connection, so the answer is never chunked and needs no parsing beyond the status line.

use std::io::{Read, Write};
use std::net::{SocketAddr, TcpStream};
use std::time::Duration;

const LOOPBACK: [u8; 4] = [127, 0, 0, 1];
const CONNECT_TIMEOUT: Duration = Duration::from_millis(800);
const READ_TIMEOUT: Duration = Duration::from_secs(3);
const HEADER_END: &[u8] = b"\r\n\r\n";
const STATUS_OK: &str = "200";

fn address(port: u16) -> SocketAddr {
    SocketAddr::from((LOOPBACK, port))
}

/// The body of GET path on 127.0.0.1:port when it answers 200; None for any other answer or none.
pub fn get(port: u16, path: &str) -> Option<Vec<u8>> {
    let mut stream = TcpStream::connect_timeout(&address(port), CONNECT_TIMEOUT).ok()?;
    stream.set_read_timeout(Some(READ_TIMEOUT)).ok()?;
    stream.set_write_timeout(Some(READ_TIMEOUT)).ok()?;
    // The runner only answers to its own Host names (a guard against DNS rebinding), 127.0.0.1:port among them.
    write!(
        stream,
        "GET {path} HTTP/1.0\r\nHost: 127.0.0.1:{port}\r\nAccept: application/json\r\n\r\n"
    )
    .ok()?;
    let mut raw = Vec::new();
    stream.read_to_end(&mut raw).ok()?;
    let split = raw
        .windows(HEADER_END.len())
        .position(|w| w == HEADER_END)?;
    let status = std::str::from_utf8(&raw[..split])
        .ok()?
        .split_whitespace()
        .nth(1)?;
    if status != STATUS_OK {
        return None;
    }
    Some(raw.split_off(split + HEADER_END.len()))
}
