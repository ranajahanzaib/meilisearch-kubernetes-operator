import * as Dialog from "@radix-ui/react-dialog";
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  Activity,
  ArrowUpRight,
  BookOpen,
  Boxes,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  CircleGauge,
  Database,
  KeyRound,
  Layers,
  Moon,
  RotateCcw,
  ScrollText,
  Search,
  Server,
  ShieldCheck,
  SlidersHorizontal,
  Sun,
} from "lucide-react";
import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  BrowserRouter,
  Link,
  NavLink,
  Route,
  Routes,
  useParams,
} from "react-router-dom";
import { isReady } from "./status";
import "./style.css";
const HealthChart = React.lazy(() => import("./health-chart"));
type Condition = {
  type: string;
  status: string;
  reason: string;
  message: string;
};
type Cluster = {
  metadata: { name: string; namespace: string; generation: number };
  spec: {
    version: string;
    storage: { size: string };
    masterKeySecretRef: { name: string; key: string };
    indexes?: { uid: string; settings?: Record<string, unknown> }[];
  };
  status?: {
    readyReplicas?: number;
    currentVersion?: string;
    conditions?: Condition[];
    indexResults?: Record<string, string>;
    endpoint?: string;
  };
};
const pages = [
  ["Overview", "/", CircleGauge],
  ["Search Clusters", "/clusters", Boxes],
  ["Upgrades", "/upgrades", ArrowUpRight],
  ["Backups", "/backups", Database],
  ["Restores", "/restores", RotateCcw],
  ["Index Settings", "/indexes", SlidersHorizontal],
  ["Credentials", "/credentials", KeyRound],
  ["Events", "/events", ScrollText],
  ["Operator Health", "/health", Server],
] as const;
let bearer = "";
async function fetchAPI(path: string) {
  const res = await fetch(path, {
    headers: bearer ? { Authorization: "Bearer " + bearer } : {},
  });
  if (!res.ok) throw new Error("Kubernetes data unavailable or access denied");
  return res.json();
}
function healthy(c: Cluster) {
  return isReady(c.status?.conditions);
}
function Badge({ good }: { good: boolean }) {
  return (
    <span className={"badge " + (good ? "good" : "warn")}>
      {good ? <CircleCheck size={13} /> : <CircleAlert size={13} />}
      {good ? "Healthy" : "Not ready"}
    </span>
  );
}
function App() {
  const [ns, setNs] = useState("");
  const [search, setSearch] = useState("");
  const [light, setLight] = useState(false);
  const q = useQuery({
    queryKey: ["clusters", ns],
    queryFn: async () => {
      let items: Cluster[] = [];
      let next = "";
      do {
        const params = new URLSearchParams();
        if (ns) params.set("namespace", ns);
        if (next) params.set("continue", next);
        const data = await fetchAPI("/api/clusters?" + params);
        items.push(...(data.items ?? []));
        next = data.metadata?.continue ?? "";
      } while (next);
      return items;
    },
    refetchInterval: 30000,
    retry: 1,
  });
  const clusters = q.data ?? [];
  const filtered = clusters.filter((c) =>
    (c.metadata.name + " " + c.metadata.namespace)
      .toLowerCase()
      .includes(search.toLowerCase()),
  );
  const table = (
    <div className="panel">
      <div className="panelhead">
        <div>
          <h2>Cluster inventory</h2>
          <p>Workloads managed by the operator</p>
        </div>
        <span className="count">{filtered.length} clusters</span>
      </div>
      <div className="scroll">
        <table>
          <thead>
            <tr>
              <th>Cluster</th>
              <th>Namespace</th>
              <th>Status</th>
              <th>Version</th>
              <th>Storage</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((c) => (
              <tr key={c.metadata.namespace + "/" + c.metadata.name}>
                <td>
                  <Link
                    className="resource"
                    to={
                      "/clusters/" +
                      c.metadata.namespace +
                      "/" +
                      c.metadata.name
                    }
                  >
                    <span className="cube">
                      <Layers size={17} />
                    </span>
                    {c.metadata.name}
                  </Link>
                </td>
                <td className="mono">{c.metadata.namespace}</td>
                <td>
                  <Badge good={healthy(c)} />
                </td>
                <td className="mono">{c.status?.currentVersion ?? "—"}</td>
                <td className="mono">{c.spec.storage.size}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!filtered.length && <p className="empty">No matching clusters.</p>}
      </div>
    </div>
  );
  const overview = (
    <>
      <div className="eyebrow">OPERATIONS / OVERVIEW</div>
      <h1>Search operations</h1>
      <p className="intro">
        Monitor your Meilisearch workloads and reconciliation status.
      </p>
      <div className="stats">
        {[
          ["Managed clusters", clusters.length, Boxes],
          ["Healthy", clusters.filter(healthy).length, ShieldCheck],
          ["Not ready", clusters.filter((c) => !healthy(c)).length, Activity],
          [
            "Namespaces",
            new Set(clusters.map((c) => c.metadata.namespace)).size,
            Layers,
          ],
        ].map(([label, value, Icon]) => {
          const I = Icon as typeof Boxes;
          return (
            <div className="stat" key={String(label)}>
              <div className="statlabel">
                {String(label)}
                <I size={18} />
              </div>
              <strong>{String(value)}</strong>
            </div>
          );
        })}
      </div>
      {q.isSuccess && (
        <ObservationHistory
          key={ns}
          clusters={clusters}
          observedAt={q.dataUpdatedAt}
        />
      )}
      {table}
    </>
  );
  return (
    <div className={"shell " + (light ? "light" : "")}>
      <aside>
        <div className="brand">
          <div className="logo">
            <Layers size={23} />
          </div>
          <div>
            MeiliOps<small>OPERATIONS CONSOLE</small>
          </div>
        </div>
        <div className="navlabel">WORKSPACE</div>
        <nav>
          {pages.map(([label, path, Icon]) => (
            <NavLink key={path} to={path} end={path === "/"}>
              <Icon size={18} />
              {label}
            </NavLink>
          ))}
        </nav>
        <div className="asidefoot">
          <span className="dot" />{" "}
          {import.meta.env.VITE_DEMO === "1"
            ? "Synthetic preview data"
            : "Kubernetes control plane"}
        </div>
      </aside>
      <main>
        <header>
          <div className="context">
            <span className="dot" />{" "}
            {import.meta.env.VITE_DEMO === "1"
              ? "Synthetic demo"
              : "Kubernetes"}
          </div>
          <div className="tools">
            <label className="search">
              <Search size={16} />
              <input
                aria-label="Search clusters"
                placeholder="Search clusters…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </label>
            <input
              className="namespace"
              aria-label="Namespace filter"
              placeholder="All namespaces"
              value={ns}
              onChange={(e) => setNs(e.target.value)}
            />
            <button onClick={() => q.refetch()} aria-label="Refresh">
              <RotateCcw size={17} />
            </button>
            <a
              href="https://www.meilisearch.com/docs"
              target="_blank"
              rel="noreferrer"
              aria-label="Meilisearch documentation"
            >
              <BookOpen size={17} />
            </a>
            <button onClick={() => setLight(!light)} aria-label="Toggle theme">
              {light ? <Moon size={17} /> : <Sun size={17} />}
            </button>
          </div>
        </header>
        <section>
          {q.isLoading ? (
            <p role="status">Loading Kubernetes resources…</p>
          ) : q.isError ? (
            <div role="alert">
              {q.error.message}
              <button
                onClick={() => {
                  bearer =
                    window.prompt(
                      "Kubernetes bearer token (held in memory only)",
                    ) ?? "";
                  q.refetch();
                }}
              >
                Authenticate
              </button>
            </div>
          ) : (
            <Routes>
              <Route path="/" element={overview} />
              <Route
                path="/clusters"
                element={
                  <>
                    <div className="eyebrow">WORKSPACE</div>
                    <h1>Search clusters</h1>
                    {table}
                  </>
                }
              />
              <Route
                path="/clusters/:namespace/:name"
                element={<Detail clusters={clusters} />}
              />
              <Route path="/events" element={<Events ns={ns} />} />
              <Route
                path="/indexes"
                element={
                  <MetadataPage
                    title="Index settings"
                    clusters={clusters}
                    field="indexes"
                  />
                }
              />
              <Route
                path="/credentials"
                element={
                  <MetadataPage
                    title="Credentials"
                    clusters={clusters}
                    field="credentials"
                  />
                }
              />
              <Route
                path="/backups"
                element={
                  <Operations kind="backups" ns={ns} clusters={clusters} />
                }
              />
              <Route
                path="/restores"
                element={
                  <Operations kind="restores" ns={ns} clusters={clusters} />
                }
              />
              <Route
                path="/upgrades"
                element={<UpgradeReadiness clusters={clusters} ns={ns} />}
              />
              <Route path="/health" element={<Health clusters={clusters} />} />
            </Routes>
          )}
        </section>
      </main>
    </div>
  );
}
function Detail({ clusters }: { clusters: Cluster[] }) {
  const { namespace, name } = useParams();
  const c = clusters.find(
    (x) => x.metadata.namespace === namespace && x.metadata.name === name,
  );
  if (!c) return <p>Cluster not found.</p>;
  return (
    <>
      <div className="eyebrow">
        <Link to="/clusters">SEARCH CLUSTERS</Link> <ChevronRight size={12} />{" "}
        {namespace}
      </div>
      <h1>{name}</h1>
      <Badge good={healthy(c)} />
      <div className="panel detail">
        <h2>Cluster configuration</h2>
        <dl>
          <dt>Desired version</dt>
          <dd>{c.spec.version}</dd>
          <dt>Storage</dt>
          <dd>{c.spec.storage.size}</dd>
          <dt>Master key Secret</dt>
          <dd>{c.spec.masterKeySecretRef.name}</dd>
          <dt>Endpoint</dt>
          <dd>{c.status?.endpoint ?? "Unavailable"}</dd>
        </dl>
        <h2>Conditions</h2>
        {c.status?.conditions?.map((x) => (
          <p key={x.type}>
            {x.type} · {x.status} · {x.reason} — {x.message}
          </p>
        ))}
      </div>
    </>
  );
}
function MetadataPage({
  title,
  clusters,
  field,
}: {
  title: string;
  clusters: Cluster[];
  field: string;
}) {
  return (
    <>
      <div className="eyebrow">WORKSPACE</div>
      <h1>{title}</h1>
      <div className="panel detail">
        {clusters.map((c) => (
          <div key={c.metadata.namespace + "/" + c.metadata.name}>
            <h2>{c.metadata.name}</h2>
            {field === "indexes" ? (
              (c.spec.indexes?.map((i) => (
                <p key={i.uid} className="mono">
                  {i.uid} · {c.status?.indexResults?.[i.uid] ?? "Unobserved"}
                </p>
              )) ?? <p>No managed indexes</p>)
            ) : (
              <p>
                Master key Secret reference ·{" "}
                <span className="mono">{c.spec.masterKeySecretRef.name}</span>
              </p>
            )}
          </div>
        ))}
      </div>
    </>
  );
}
function Events({ ns }: { ns: string }) {
  const q = useQuery({
    queryKey: ["events", ns],
    queryFn: () => fetchAPI("/api/events?namespace=" + encodeURIComponent(ns)),
  });
  return (
    <>
      <div className="eyebrow">WORKSPACE</div>
      <h1>Events</h1>
      <div className="panel detail">
        {q.isLoading
          ? "Loading…"
          : q.isError
            ? "Events unavailable"
            : q.data.items.map(
                (
                  e: {
                    time: string;
                    resource: string;
                    reason: string;
                    type: string;
                  },
                  i: number,
                ) => (
                  <p key={i} className="mono">
                    {e.time} · {e.resource} · {e.type} · {e.reason}
                  </p>
                ),
              )}
      </div>
    </>
  );
}

type Operation = {
  metadata: { name: string; namespace: string };
  spec: { clusterName?: string; backupName?: string; targetName?: string };
  status?: {
    phase?: string;
    message?: string;
    version?: string;
    objectKey?: string;
  };
};
function ObservationHistory({
  clusters,
  observedAt,
}: {
  clusters: Cluster[];
  observedAt: number;
}) {
  const [points, setPoints] = useState<
    { time: number; healthy: number; notReady: number }[]
  >([]);
  useEffect(() => {
    if (!observedAt) return;
    setPoints((previous) => {
      if (previous.at(-1)?.time === observedAt) return previous;
      const ready = clusters.filter(healthy).length;
      return [
        ...previous,
        { time: observedAt, healthy: ready, notReady: clusters.length - ready },
      ].slice(-30);
    });
  }, [clusters, observedAt]);
  if (points.length < 2) return null;
  return (
    <div className="panel detail history">
      <h2>Observed cluster health</h2>
      <p className="intro">Samples collected during this browser session.</p>
      <div aria-hidden="true" style={{ height: 180 }}>
        <React.Suspense fallback={<span>Loading chart…</span>}>
          <HealthChart points={points} />
        </React.Suspense>
      </div>
      <details>
        <summary>View health samples</summary>
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Healthy</th>
              <th>Not ready</th>
            </tr>
          </thead>
          <tbody>
            {points.map((p) => (
              <tr key={p.time}>
                <td>{new Date(p.time).toLocaleTimeString()}</td>
                <td>{p.healthy}</td>
                <td>{p.notReady}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </div>
  );
}
function Operations({
  kind,
  ns,
  clusters,
}: {
  kind: "backups" | "restores";
  ns: string;
  clusters: Cluster[];
}) {
  const client = useQueryClient();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [chosen, setChosen] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const q = useQuery({
    queryKey: [kind, ns],
    queryFn: async () => {
      let items: Operation[] = [];
      let next = "";
      do {
        const p = new URLSearchParams();
        if (ns) p.set("namespace", ns);
        if (next) p.set("continue", next);
        const data = await fetchAPI("/api/" + kind + "?" + p);
        items.push(...(data.items ?? []));
        next = data.metadata?.continue ?? "";
      } while (next);
      return items;
    },
  });
  async function submit() {
    const c = clusters.find(
      (x) => x.metadata.namespace + "/" + x.metadata.name === chosen,
    );
    if (!c) return;
    setBusy(true);
    setMessage("");
    try {
      const res = await fetch("/api/backups", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(bearer ? { Authorization: "Bearer " + bearer } : {}),
        },
        body: JSON.stringify({
          namespace: c.metadata.namespace,
          cluster: c.metadata.name,
        }),
      });
      if (!res.ok) throw new Error("Backup request denied or failed");
      setDialogOpen(false);
      await client.invalidateQueries({ queryKey: ["backups"] });
      setMessage("Backup requested.");
    } catch (e) {
      setMessage((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className="eyebrow">WORKSPACE</div>
      <div className="titleline">
        <h1>{kind === "backups" ? "Backups" : "Restores"}</h1>
        {kind === "restores" && <RestoreRequest ns={ns} />}
        {kind === "backups" && (
          <button
            className="primary"
            onClick={() => {
              setMessage("");
              setChosen("");
              setDialogOpen(true);
            }}
          >
            Request backup
          </button>
        )}
      </div>
      {message && <p role="status">{message}</p>}
      <div className="panel scroll">
        {q.isLoading ? (
          <p className="empty">Loading operations…</p>
        ) : q.isError ? (
          <p role="alert" className="empty">
            Operations unavailable or access denied.
          </p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Operation</th>
                <th>Namespace</th>
                <th>Source</th>
                <th>Phase</th>
                <th>Details</th>
              </tr>
            </thead>
            <tbody>
              {(q.data ?? []).map((o) => (
                <tr key={o.metadata.namespace + "/" + o.metadata.name}>
                  <td className="mono">{o.metadata.name}</td>
                  <td>{o.metadata.namespace}</td>
                  <td>{o.spec.clusterName ?? o.spec.backupName}</td>
                  <td>{o.status?.phase ?? "Pending"}</td>
                  <td>{o.status?.message ?? "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {q.data?.length === 0 && <p className="empty">No operations found.</p>}
      </div>
      <Dialog.Root open={dialogOpen} onOpenChange={setDialogOpen}>
        <Dialog.Portal container={document.querySelector(".shell")}>
          <Dialog.Overlay className="dialog-overlay" />
          <Dialog.Content className="radix-dialog">
            <Dialog.Title>Request a backup</Dialog.Title>
            <Dialog.Description className="intro">
              Create a logical dump and upload it to the cluster’s configured
              destination.
            </Dialog.Description>
            <label className="field">
              Search cluster
              <select
                value={chosen}
                onChange={(e) => setChosen(e.target.value)}
              >
                <option value="">Select cluster</option>
                {clusters.map((c) => (
                  <option
                    key={c.metadata.namespace + "/" + c.metadata.name}
                    value={c.metadata.namespace + "/" + c.metadata.name}
                  >
                    {c.metadata.namespace}/{c.metadata.name}
                  </option>
                ))}
              </select>
            </label>
            {message && <p role="alert">{message}</p>}
            <div className="dialogactions">
              <Dialog.Close asChild>
                <button>Cancel</button>
              </Dialog.Close>
              <button
                className="primary"
                disabled={!chosen || busy}
                onClick={submit}
              >
                Confirm backup
              </button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}

function RestoreRequest({ ns }: { ns: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const client = useQueryClient();
  const [selected, setSelected] = useState("");
  const [name, setName] = useState("");
  const [secret, setSecret] = useState("");
  const [size, setSize] = useState("20Gi");
  const [review, setReview] = useState(false);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const q = useQuery({
    queryKey: ["restore-sources", ns],
    queryFn: async () => {
      let items: Operation[] = [];
      let next = "";
      do {
        const p = new URLSearchParams();
        if (ns) p.set("namespace", ns);
        if (next) p.set("continue", next);
        const d = await fetchAPI("/api/backups?" + p);
        items.push(...(d.items ?? []));
        next = d.metadata?.continue ?? "";
      } while (next);
      return items.filter((o) => o.status?.phase === "Verified");
    },
  });
  const source = q.data?.find(
    (o) => o.metadata.namespace + "/" + o.metadata.name === selected,
  );
  async function submit(dryRun: boolean) {
    if (!source?.status?.version) return;
    setBusy(true);
    setMessage("");
    const spec = {
      backupName: source.metadata.name,
      targetName: name,
      targetSpec: {
        version: source.status.version,
        replicas: 1,
        storage: { size },
        masterKeySecretRef: { name: secret, key: "master-key" },
      },
    };
    try {
      const res = await fetch("/api/restores", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(bearer ? { Authorization: "Bearer " + bearer } : {}),
        },
        body: JSON.stringify({
          namespace: source.metadata.namespace,
          spec,
          dryRun,
        }),
      });
      if (!res.ok)
        throw new Error("Restore validation or authorization failed");
      if (dryRun) {
        setReview(true);
      } else {
        dialog.current?.close();
        await client.invalidateQueries({ queryKey: ["restores"] });
      }
    } catch (e) {
      setMessage((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button
        className="primary"
        onClick={() => {
          setSelected("");
          setName("");
          setSecret("");
          setReview(false);
          setMessage("");
          dialog.current?.showModal();
        }}
      >
        Request restore
      </button>
      <dialog ref={dialog}>
        <h2>Restore an isolated cluster</h2>
        <p className="intro">
          The source remains untouched. Validate the recovered data before
          switching traffic.
        </p>
        {review ? (
          <div className="detail">
            <h2>Review request</h2>
            <p>
              {source?.metadata.namespace}/{name} · {source?.status?.version} ·{" "}
              {size}
            </p>
            <p>Master Secret: {secret}</p>
            <p>Backup: {source?.metadata.name}</p>
          </div>
        ) : (
          <>
            <label className="field">
              Verified backup
              <select
                value={selected}
                onChange={(e) => setSelected(e.target.value)}
              >
                <option value="">Select backup</option>
                {q.data?.map((o) => (
                  <option
                    key={o.metadata.namespace + "/" + o.metadata.name}
                    value={o.metadata.namespace + "/" + o.metadata.name}
                  >
                    {o.metadata.namespace}/{o.metadata.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              New cluster name
              <input value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            <label className="field">
              Master Secret name
              <input
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
              />
            </label>
            <label className="field">
              Volume size
              <input value={size} onChange={(e) => setSize(e.target.value)} />
            </label>
          </>
        )}
        {message && <p role="alert">{message}</p>}
        <div className="dialogactions">
          <button
            onClick={() =>
              review ? setReview(false) : dialog.current?.close()
            }
          >
            {review ? "Back" : "Cancel"}
          </button>
          <button
            className="primary"
            disabled={!source || !name || !secret || !size || busy}
            onClick={() => submit(!review)}
          >
            {review ? "Confirm restore" : "Validate"}
          </button>
        </div>
      </dialog>
    </>
  );
}
type UpgradeOperation = {
  metadata: { name: string; namespace: string };
  spec: { clusterName: string; targetVersion: string };
  status?: {
    phase: string;
    sourceVersion: string;
    message: string;
    checks?: Record<string, string>;
  };
};
function UpgradeReadiness({
  clusters,
  ns,
}: {
  clusters: Cluster[];
  ns: string;
}) {
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState("");
  const [version, setVersion] = useState("");
  const [message, setMessage] = useState("");
  const q = useQuery({
    queryKey: ["upgrades", ns],
    queryFn: async () => {
      let items: UpgradeOperation[] = [];
      let next = "";
      do {
        const p = new URLSearchParams();
        if (ns) p.set("namespace", ns);
        if (next) p.set("continue", next);
        const data = await fetchAPI("/api/upgrades?" + p);
        items.push(...(data.items ?? []));
        next = data.metadata?.continue ?? "";
      } while (next);
      return items;
    },
  });
  async function request() {
    const c = clusters.find(
      (c) => c.metadata.namespace + "/" + c.metadata.name === chosen,
    );
    if (!c) return;
    try {
      const res = await fetch("/api/upgrades", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(bearer ? { Authorization: "Bearer " + bearer } : {}),
        },
        body: JSON.stringify({
          namespace: c.metadata.namespace,
          spec: { clusterName: c.metadata.name, targetVersion: version },
        }),
      });
      if (!res.ok) throw new Error("Preflight request denied or invalid");
      setOpen(false);
      setMessage("Preflight requested. No workload changes were authorized.");
      await client.invalidateQueries({ queryKey: ["upgrades"] });
    } catch (e) {
      setMessage((e as Error).message);
    }
  }
  return (
    <>
      <div className="eyebrow">WORKSPACE</div>
      <div className="titleline">
        <h1>Upgrade readiness</h1>
        <button
          className="primary"
          onClick={() => {
            setOpen(true);
            setChosen("");
            setVersion("");
            setMessage("");
          }}
        >
          Request preflight
        </button>
      </div>
      <p className="intro">
        Migration execution remains blocked until a verified path and
        maintenance contract exist.
      </p>
      {message && <p role="status">{message}</p>}
      {q.isLoading ? (
        <p>Loading upgrades…</p>
      ) : q.isError ? (
        <p role="alert">Upgrade operations unavailable or access denied.</p>
      ) : (
        <div className="panel detail">
          {(q.data ?? []).map((u) => (
            <article key={u.metadata.namespace + "/" + u.metadata.name}>
              <h2>{u.metadata.name}</h2>
              <p className="mono">
                {u.metadata.namespace}/{u.spec.clusterName} ·{" "}
                {u.status?.sourceVersion ?? "Unknown"} → {u.spec.targetVersion}
              </p>
              <p>
                {u.status?.phase ?? "Pending"} · {u.status?.message}
              </p>
              <dl>
                {Object.entries(u.status?.checks ?? {}).map(([name, value]) => (
                  <React.Fragment key={name}>
                    <dt>{name}</dt>
                    <dd>{value}</dd>
                  </React.Fragment>
                ))}
              </dl>
            </article>
          ))}
          {(q.data?.length ?? 0) === 0 && <p>No upgrade requests found.</p>}
        </div>
      )}
      <Dialog.Root open={open} onOpenChange={setOpen}>
        <Dialog.Portal container={document.querySelector(".shell")}>
          <Dialog.Overlay className="dialog-overlay" />
          <Dialog.Content className="radix-dialog">
            <Dialog.Title>Request upgrade preflight</Dialog.Title>
            <Dialog.Description className="intro">
              This checks readiness only. No workload or traffic changes will be
              made.
            </Dialog.Description>
            <label className="field">
              Source cluster
              <select
                value={chosen}
                onChange={(e) => setChosen(e.target.value)}
              >
                <option value="">Select cluster</option>
                {clusters.map((c) => (
                  <option
                    key={c.metadata.namespace + "/" + c.metadata.name}
                    value={c.metadata.namespace + "/" + c.metadata.name}
                  >
                    {c.metadata.namespace}/{c.metadata.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              Target version
              <input
                placeholder="v1.60.2"
                value={version}
                onChange={(e) => setVersion(e.target.value)}
              />
            </label>
            {message && <p role="alert">{message}</p>}
            <div className="dialogactions">
              <Dialog.Close asChild>
                <button>Cancel</button>
              </Dialog.Close>
              <button
                className="primary"
                disabled={!chosen || !/^v[0-9]+\.[0-9]+\.[0-9]+$/.test(version)}
                onClick={request}
              >
                Request preflight
              </button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}
function Health({ clusters }: { clusters: Cluster[] }) {
  return (
    <>
      <div className="eyebrow">WORKSPACE</div>
      <h1>Operator health</h1>
      <div className="panel detail">
        <h2>Observed reconciliation</h2>
        <p>
          {clusters.filter(healthy).length} of {clusters.length} workloads
          report Ready.
        </p>
        <p className="intro">
          Controller metrics are unavailable through this connection.
        </p>
        {clusters.map((c) => (
          <p
            key={c.metadata.namespace + "/" + c.metadata.name}
            className="mono"
          >
            {c.metadata.namespace}/{c.metadata.name} ·{" "}
            {c.status?.conditions?.find((x) => x.type === "Ready")?.reason ??
              "Unobserved"}
          </p>
        ))}
      </div>
    </>
  );
}
const qc = new QueryClient();
createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={qc}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
);
