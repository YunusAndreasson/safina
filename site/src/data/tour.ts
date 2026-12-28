import type { ImageMetadata } from "astro";
import workloads from "../assets/shots/workloads.png";
import workloadsM from "../assets/shots/workloads-m.png";
import failing from "../assets/shots/failing.png";
import failingM from "../assets/shots/failing-m.png";
import logs from "../assets/shots/logs.png";
import logsM from "../assets/shots/logs-m.png";
import events from "../assets/shots/events.png";
import eventsM from "../assets/shots/events-m.png";
import hot from "../assets/shots/hot.png";
import hotM from "../assets/shots/hot-m.png";
import metrics from "../assets/shots/metrics.png";
import metricsM from "../assets/shots/metrics-m.png";
import workloadsCast from "../assets/casts/workloads.cast?url";
import failingCast from "../assets/casts/failing.cast?url";
import logsCast from "../assets/casts/logs.cast?url";
import eventsCast from "../assets/casts/events.cast?url";
import hotCast from "../assets/casts/hot.cast?url";
import metricsCast from "../assets/casts/metrics.cast?url";

// The tour: real screens from a real session against the demo cluster
// (site/scripts), one per key. All of these keys only read the cluster.
export interface Stop {
  id: string;
  /** KeyboardEvent.key that selects this stop */
  key: string;
  /** what the keycap shows */
  glyph: string;
  name: string;
  /** Plain text; `_word_` marks an Arabic term (lib/typeset `runs`). */
  caption: string;
  alt: string;
  shot: ImageMetadata;
  crop: ImageMetadata;
  /** The still's name in crops.json (its crop boxes). */
  still: "workloads" | "failing" | "logs" | "events" | "hot" | "metrics";
  /** The key's moment, recorded (asciicast): it plays over the screen and
   *  ends on this stop's still. */
  cast?: string;
}

export const tour = [
  {
    id: "drill",
    key: "Enter",
    glyph: "↵",
    name: "Drill in",
    caption:
      "Press Enter to open a namespace, workload or pod. Esc takes you back.",
    alt: "Workloads by type, readiness and CPU and memory trends. No replicas are ready for ledger-api or search-indexer. The cursor is on ledger-db, a healthy StatefulSet with 1 of 1 ready, two rows below ledger-api.",
    shot: workloads,
    still: "workloads",
    cast: workloadsCast,
    crop: workloadsM,
  },
  {
    id: "next",
    key: "n",
    glyph: "n",
    name: "Next failing",
    caption: "Jump to the first unhealthy resource in the list.",
    alt: "The cursor is on ledger-api. The Inspector reports Unavailable, with 2 updated, 0 ready and 2 desired. It lists the rollout strategy, selector, image and CPU limits.",
    shot: failing,
    still: "failing",
    cast: failingCast,
    crop: failingM,
  },
  {
    id: "logs",
    key: "l",
    glyph: "l",
    name: "Logs",
    caption: "Follow live logs or read the previous container’s logs.",
    alt: "Both ledger-api pods have restarted 7 times. One starts at 11:15:50 and tries the database three times. DNS cannot resolve ledger-db-primary. Four seconds after startup, the pod logs a panic and a Go stack trace.",
    shot: logs,
    still: "logs",
    cast: logsCast,
    crop: logsM,
  },
  {
    id: "events",
    key: "e",
    glyph: "e",
    name: "Events",
    caption: "Check events for scheduling errors and restart delays.",
    alt: "Kubernetes scheduled the pod 16 minutes ago. Events show 9 image pulls, 9 container starts and 19 restart back-off warnings, newest first.",
    shot: events,
    still: "events",
    cast: eventsCast,
    crop: eventsM,
  },
  {
    id: "hot",
    key: "h",
    glyph: "h",
    name: "Hot pods",
    caption: "Rank pods across the cluster by CPU use.",
    alt: "Hot pods ranked by CPU use. At 734m, settlement-worker leads two payments-api pods. Each row includes the namespace, status, memory and restarts.",
    shot: hot,
    still: "hot",
    cast: hotCast,
    crop: hotM,
  },
  {
    id: "metrics",
    key: "m",
    glyph: "m",
    name: "Metrics",
    caption:
      "Check CPU and memory use over five minutes to six hours.",
    alt: "Over 15 minutes, settlement-worker CPU usage peaked at 767m and ended at 366m. Memory stayed near 2Mi and peaked at 3Mi. A gap marks missing samples.",
    shot: metrics,
    still: "metrics",
    cast: metricsCast,
    crop: metricsM,
  },
] satisfies [Stop, ...Stop[]];
