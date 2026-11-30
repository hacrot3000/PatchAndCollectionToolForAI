//! Development-only stage adapter for the pinned omp-edit API.
//! Copy into an isolated upstream checkout's crates/edit/examples directory.
//! Do not run outside the isolated fixture sandbox. No EditWriter or Session.
use std::{collections::BTreeMap, io::{self, Read}, path::{Path, PathBuf}, sync::Arc};

use omp_edit::{ArgSnapshot, EditError, EditResult, EditStore, FileOp, Location, ModeEngine, PathPolicy, Resolved,
    files::{FileRead, FileSource}, modes::hashline::HashlineEngine,
    text::{detect_line_ending, normalize_to_lf, strip_bom}};
use serde_json::{Value, json};

const PIN: &str = "fbac17db52765f7e09916c08f9020000ef37a824";
const LIMIT: usize = 1024 * 1024;
const ROOT: &str = "/fixture";

fn err(s: &str) -> EditError { EditError::apply(s.to_owned()) }

fn valid_name(name: &str) -> bool {
    !name.is_empty() && name.len() <= 256 && !name.ends_with(".ipynb")
        && name.split('/').all(|p| !p.is_empty() && p != "." && p != ".."
            && p.bytes().all(|b| b.is_ascii_alphanumeric() || b"._-".contains(&b)))
}

fn location(name: &str) -> Location { Location::Disk(Path::new(ROOT).join(name)) }

struct VirtualFiles {
    policy: PathPolicy,
    // None explicitly authorizes a nonexistent virtual path.
    entries: BTreeMap<Location, Option<Arc<FileRead>>>,
}

impl VirtualFiles {
    fn new() -> Self {
        Self { policy: PathPolicy {
            cwd: PathBuf::from(ROOT), home_dir: PathBuf::from(ROOT),
            url_schemes: vec![], url_alias_schemes: vec![],
            plan_writable_roots: vec![], plan_active: false, block_auto_generated: false,
        }, entries: BTreeMap::new() }
    }

    fn allowed(&self, location: &Location) -> EditResult<()> {
        if self.entries.contains_key(location) { Ok(()) } else { Err(err("virtual path not in allowlist")) }
    }
}

impl FileSource for VirtualFiles {
    fn policy(&self) -> &PathPolicy { &self.policy }

    fn resolve(&mut self, authored: &str, must_exist: bool) -> EditResult<Resolved> {
        let name = authored.strip_prefix("/fixture/").unwrap_or(authored);
        if !valid_name(name) { return Err(err("invalid virtual path")); }
        let location = location(name);
        self.allowed(&location)?;
        if must_exist && !self.exists(&location) { return Err(err("virtual file not found")); }
        Ok(Resolved { location, display: name.to_owned() })
    }

    fn exists(&mut self, location: &Location) -> bool {
        self.entries.get(location).is_some_and(Option::is_some)
    }

    fn read(&mut self, authored: &str) -> EditResult<Arc<FileRead>> {
        let resolved = self.resolve(authored, true)?;
        self.try_read(&resolved)?.ok_or_else(|| err("virtual file not found"))
    }

    fn try_read(&mut self, resolved: &Resolved) -> EditResult<Option<Arc<FileRead>>> {
        self.allowed(&resolved.location)?;
        Ok(self.entries.get(&resolved.location).and_then(|v| v.clone()))
    }

    fn clear(&mut self) {} // snapshots remain immutable
}

fn stage(request: Value) -> Result<Value, String> {
    if request["version"].as_u64() != Some(1) || request["upstream_sha"].as_str() != Some(PIN) {
        return Err("oracle contract/pin mismatch".into());
    }
    let snapshots = request["snapshots"].as_array().ok_or("missing snapshots")?;
    if snapshots.is_empty() || snapshots.len() > 32 { return Err("snapshot count limit".into()); }
    let mut files = VirtualFiles::new();
    let store = EditStore::new();
    let mut tags = BTreeMap::new();
    let mut ids = std::collections::BTreeSet::new();
    for item in snapshots {
        let name = item["virtual_path"].as_str().ok_or("missing virtual path")?;
        let id = item["id"].as_str().ok_or("missing snapshot id")?;
        if id.is_empty() || !ids.insert(id) || !valid_name(name) { return Err("invalid or duplicate virtual identity".into()); }
        let loc = location(name);
        if files.entries.contains_key(&loc) { return Err("duplicate virtual path".into()); }
        if item.get("raw").is_some_and(Value::is_null) {
            files.entries.insert(loc, None);
            continue;
        }
        let raw = item["raw"].as_str().ok_or("missing UTF-8 snapshot")?;
        let (bom, body) = strip_bom(raw);
        let text = normalize_to_lf(body).into_owned();
        let count = text.lines().count();
        let seen = item["seen_lines"].as_array().ok_or("missing seen lines")?.iter()
            .map(|line| line.as_u64().and_then(|n| u32::try_from(n).ok())
                .filter(|n| *n > 0 && (*n as usize) <= count)
                .ok_or("invalid seen line"))
            .collect::<Result<Vec<_>, _>>()?;
        let canonical = loc.canonical_key();
        let tag = store.record(&canonical, &text, Some(&seen));
        tags.insert(id.to_owned(), tag);
        let resolved = Resolved { location: loc.clone(), display: name.to_owned() };
        let read = FileRead { resolved, canonical, raw: raw.to_owned(), bom,
            ending: detect_line_ending(body), text, is_notebook: false };
        files.entries.insert(loc, Some(Arc::new(read)));
    }
    // A null syntax request only returns upstream tags for the same snapshots.
    if request.get("syntax").is_some_and(Value::is_null) {
        return Ok(json!({"version":1,"upstream_sha":PIN,"tags":tags,"staged":[],"diagnostics":[]}));
    }
    let input = request["syntax"].as_str().ok_or("missing complete syntax")?;
    if input.is_empty() || input.len() > LIMIT { return Err("syntax length limit".into()); }
    let args = ArgSnapshot { input: Some(input.to_owned()), complete: true, ..ArgSnapshot::default() };
    let engine = HashlineEngine { enforce_seen_lines: true, max_columns: LIMIT };
    let staged = match engine.stage(&args, &mut files, &store) {
        Ok(value) => value,
        Err(error) => return Ok(json!({"version":1,"upstream_sha":PIN,"tags":tags,
            "staged":[],"diagnostics":[error.to_string()]})),
    };
    if staged.len() > 64 { return Err("staged count limit".into()); }
    let mut output = Vec::new();
    for item in staged {
        files.allowed(&item.location).map_err(|e| e.to_string())?;
        if let Some(destination) = &item.move_to {
            files.allowed(&destination.location).map_err(|e| e.to_string())?;
        }
        let op = if item.op == FileOp::Noop { "noop" } else { item.op.as_str() };
        let after_raw = if item.op == FileOp::Noop { item.before_raw.clone() } else { item.persisted };
        output.push(json!({"virtual_path": item.location.as_text(), "op": op,
            "move_to": item.move_to.as_ref().and_then(|v| v.location.as_text()),
            "before_raw":item.before_raw, "after_raw":after_raw,
            "warnings":item.warnings}));
    }
    Ok(json!({"version":1,"upstream_sha":PIN,"tags":tags,"staged":output,"diagnostics":[]}))
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut input = String::new();
    io::stdin().take((LIMIT + 1) as u64).read_to_string(&mut input)?;
    if input.len() > LIMIT { return Err("input too large".into()); }
    let request: Value = serde_json::from_str(&input)?;
    let result = stage(request).map_err(io::Error::other)?;
    let serialized = serde_json::to_string(&result)?;
    if serialized.len() > 4 * LIMIT { return Err("output too large".into()); }
    println!("{serialized}");
    Ok(())
}
