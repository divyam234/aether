use oxreact_native::{Module, export, handlers};
use serde::Serialize;

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct StartupConfig {
    pub server_url: Option<String>,
    pub initial_route: Option<String>,
    pub version: String,
}

pub fn normalize_server_origin(raw: &str) -> Option<String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() || trimmed.chars().any(char::is_whitespace) {
        return None;
    }
    let (scheme, rest) = if let Some(rest) = trimmed.strip_prefix("http://") {
        ("http://", rest)
    } else if let Some(rest) = trimmed.strip_prefix("https://") {
        ("https://", rest)
    } else {
        return None;
    };
    if rest.contains('?') || rest.contains('#') || rest.contains('@') {
        return None;
    }
    let without_trailing_slash = rest.strip_suffix('/').unwrap_or(rest);
    if without_trailing_slash.is_empty() || without_trailing_slash.contains('/') {
        return None;
    }
    // Reject empty host before a port (e.g. "http://:8096") or empty IPv6 brackets.
    if without_trailing_slash.starts_with(':') {
        return None;
    }
    if let Some(after_open) = without_trailing_slash.strip_prefix('[') {
        let Some((ipv6, tail)) = after_open.split_once(']') else {
            return None;
        };
        if ipv6.is_empty() {
            return None;
        }
        if !tail.is_empty() {
            let Some(port) = tail.strip_prefix(':') else {
                return None;
            };
            if port.is_empty() || !port.chars().all(|c| c.is_ascii_digit()) {
                return None;
            }
        }
    } else if let Some((host, port)) = without_trailing_slash.split_once(':') {
        if host.is_empty() || port.is_empty() || !port.chars().all(|c| c.is_ascii_digit()) {
            return None;
        }
    }
    Some(format!("{scheme}{without_trailing_slash}"))
}

pub fn normalize_initial_route(raw: &str) -> Option<String> {
    let trimmed = raw.trim();
    if trimmed.starts_with('/') && !trimmed.chars().any(char::is_whitespace) {
        Some(trimmed.to_owned())
    } else {
        None
    }
}

pub fn resolve_startup_config<I, S>(
    args: I,
    env_url: Option<&str>,
    env_route: Option<&str>,
) -> StartupConfig
where
    I: IntoIterator<Item = S>,
    S: AsRef<str>,
{
    let mut cli_server: Option<String> = None;
    let mut cli_route: Option<String> = None;
    let mut iter = args.into_iter();
    while let Some(arg) = iter.next() {
        let arg = arg.as_ref();
        if let Some(value) = arg.strip_prefix("--server=") {
            cli_server = Some(value.to_owned());
        } else if arg == "--server" {
            if let Some(value) = iter.next() {
                cli_server = Some(value.as_ref().to_owned());
            }
        } else if let Some(value) = arg.strip_prefix("--route=") {
            cli_route = Some(value.to_owned());
        } else if arg == "--route" {
            if let Some(value) = iter.next() {
                cli_route = Some(value.as_ref().to_owned());
            }
        }
    }

    let server_url = cli_server
        .as_deref()
        .and_then(normalize_server_origin)
        .or_else(|| env_url.and_then(normalize_server_origin));
    let initial_route = cli_route
        .as_deref()
        .and_then(normalize_initial_route)
        .or_else(|| env_route.and_then(normalize_initial_route));

    StartupConfig {
        server_url,
        initial_route,
        version: env!("CARGO_PKG_VERSION").to_owned(),
    }
}

#[export]
fn startup_config() -> StartupConfig {
    let env_url = std::env::var("AETHER_DESKTOP_URL").ok();
    let env_route = std::env::var("AETHER_DESKTOP_ROUTE").ok();
    resolve_startup_config(
        std::env::args().skip(1),
        env_url.as_deref(),
        env_route.as_deref(),
    )
}

pub fn modules() -> Vec<Module> {
    vec![Module::new("aether").commands(handlers![startup_config])]
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalizes_valid_server_origins() {
        assert_eq!(
            normalize_server_origin("http://127.0.0.1:8096/"),
            Some("http://127.0.0.1:8096".to_owned())
        );
        assert_eq!(
            normalize_server_origin("  https://media.example.com  "),
            Some("https://media.example.com".to_owned())
        );
        assert_eq!(
            normalize_server_origin("http://[::1]:8096/"),
            Some("http://[::1]:8096".to_owned())
        );
    }

    #[test]
    fn rejects_invalid_server_origins() {
        for bad in [
            "",
            "   ",
            "ftp://example.com",
            "127.0.0.1:8096",
            "http://",
            "http://:8096",
            "http://example.com/subpath",
            "http://example.com?foo=bar",
            "http://example.com#hash",
            "http://user:pass@example.com",
            "http://example.com:abc",
            "http://bad host:8096",
            "http://[]",
        ] {
            assert_eq!(normalize_server_origin(bad), None, "should reject {bad:?}");
        }
    }

    #[test]
    fn validates_initial_routes() {
        assert_eq!(
            normalize_initial_route("/settings"),
            Some("/settings".to_owned())
        );
        assert_eq!(
            normalize_initial_route("  /movie/tmdb:movie:603 "),
            Some("/movie/tmdb:movie:603".to_owned())
        );
        assert_eq!(normalize_initial_route("settings"), None);
        assert_eq!(normalize_initial_route("https://evil.example/x"), None);
        assert_eq!(normalize_initial_route("/bad route"), None);
        assert_eq!(normalize_initial_route(""), None);
    }

    #[test]
    fn cli_args_override_env_and_fallback_when_invalid() {
        let cfg = resolve_startup_config(
            ["--server", "https://cli.example.com/", "--route=/settings"],
            Some("http://env.example.com:8096"),
            Some("/discover"),
        );
        assert_eq!(cfg.server_url.as_deref(), Some("https://cli.example.com"));
        assert_eq!(cfg.initial_route.as_deref(), Some("/settings"));
        assert_eq!(cfg.version, env!("CARGO_PKG_VERSION"));

        let eq_cfg = resolve_startup_config(
            ["--server=http://100.72.142.102:8096"],
            Some("http://env.example.com:8096"),
            Some("/library"),
        );
        assert_eq!(
            eq_cfg.server_url.as_deref(),
            Some("http://100.72.142.102:8096")
        );
        assert_eq!(eq_cfg.initial_route.as_deref(), Some("/library"));

        let fallback = resolve_startup_config(
            ["--server", "ftp://invalid", "--route", "relative"],
            Some("http://env.example.com:8096/"),
            Some("/movies"),
        );
        assert_eq!(
            fallback.server_url.as_deref(),
            Some("http://env.example.com:8096")
        );
        assert_eq!(fallback.initial_route.as_deref(), Some("/movies"));

        let empty = resolve_startup_config([] as [&str; 0], None, None);
        assert_eq!(empty.server_url, None);
        assert_eq!(empty.initial_route, None);
    }
}
