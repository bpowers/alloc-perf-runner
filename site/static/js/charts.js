(function () {
  "use strict";

  var ALLOCATOR_COLORS = {
    glibc: "#565f89",
    mesh: "#7aa2f7",
    mimalloc: "#9ece6a",
    jemalloc: "#ff9e64",
    tcmalloc: "#bb9af7",
    hoard: "#7dcfff",
  };

  var FALLBACK_COLORS = [
    "#f7768e",
    "#e0af68",
    "#73daca",
    "#b4f9f8",
    "#2ac3de",
  ];

  function getColor(allocator, idx) {
    if (ALLOCATOR_COLORS[allocator]) {
      return ALLOCATOR_COLORS[allocator];
    }
    return FALLBACK_COLORS[idx % FALLBACK_COLORS.length];
  }

  // Parse a single benchstat line into metric values.
  // Line format: "BenchmarkName 1 <elapsed> ns/op <rss> rss-bytes <user> user-ns/op <sys> sys-ns/op <faults> page-faults <reclaims> page-reclaims"
  function parseLine(line) {
    var fields = line.split(/\s+/);
    var result = {};
    for (var i = 1; i < fields.length - 1; i++) {
      var unit = fields[i + 1];
      if (
        unit === "ns/op" ||
        unit === "rss-bytes" ||
        unit === "user-ns/op" ||
        unit === "sys-ns/op" ||
        unit === "page-faults" ||
        unit === "page-reclaims"
      ) {
        result[unit] = parseFloat(fields[i]);
      }
    }
    return result;
  }

  // Compute median of an array of numbers.
  function median(values) {
    if (values.length === 0) return 0;
    var sorted = values.slice().sort(function (a, b) {
      return a - b;
    });
    var mid = Math.floor(sorted.length / 2);
    if (sorted.length % 2 === 0) {
      return (sorted[mid - 1] + sorted[mid]) / 2;
    }
    return sorted[mid];
  }

  // Extract median value of a metric across all lines for a given commit+benchmark.
  function medianMetric(lines, metricKey) {
    var values = [];
    for (var i = 0; i < lines.length; i++) {
      var parsed = parseLine(lines[i]);
      if (parsed[metricKey] !== undefined) {
        values.push(parsed[metricKey]);
      }
    }
    return median(values);
  }

  // Format nanoseconds for display.
  function formatNs(ns) {
    if (ns >= 1e9) {
      return (ns / 1e9).toFixed(2) + " s";
    }
    if (ns >= 1e6) {
      return (ns / 1e6).toFixed(1) + " ms";
    }
    return (ns / 1e3).toFixed(0) + " us";
  }

  // Format bytes for display.
  function formatBytes(bytes) {
    if (bytes >= 1e9) {
      return (bytes / 1e9).toFixed(2) + " GB";
    }
    if (bytes >= 1e6) {
      return (bytes / 1e6).toFixed(1) + " MB";
    }
    if (bytes >= 1e3) {
      return (bytes / 1e3).toFixed(1) + " KB";
    }
    return bytes + " B";
  }

  // Collect the set of unique benchmark names across all allocators for a machine.
  function collectBenchmarkNames(machineData) {
    var nameSet = {};
    var names = [];
    var allocators = Object.keys(machineData.allocators);
    for (var a = 0; a < allocators.length; a++) {
      var commits = machineData.allocators[allocators[a]].commits;
      for (var c = 0; c < commits.length; c++) {
        var benchmarks = commits[c].benchmarks;
        for (var b = 0; b < benchmarks.length; b++) {
          if (!nameSet[benchmarks[b].name]) {
            nameSet[benchmarks[b].name] = true;
            names.push(benchmarks[b].name);
          }
        }
      }
    }
    return names;
  }

  // Build chart datasets for a given benchmark name, metric, and machine data.
  function buildDatasets(machineData, benchName, metricKey) {
    var allocators = Object.keys(machineData.allocators).sort();
    var datasets = [];
    for (var a = 0; a < allocators.length; a++) {
      var allocName = allocators[a];
      var commits = machineData.allocators[allocName].commits;
      var points = [];
      for (var c = 0; c < commits.length; c++) {
        var commit = commits[c];
        var bench = null;
        for (var b = 0; b < commit.benchmarks.length; b++) {
          if (commit.benchmarks[b].name === benchName) {
            bench = commit.benchmarks[b];
            break;
          }
        }
        if (!bench) continue;
        if (!commit.date) continue;
        var val = medianMetric(bench.lines, metricKey);
        points.push({
          x: commit.date,
          y: val,
          sha: commit.sha,
        });
      }
      if (points.length === 0) continue;
      datasets.push({
        label: allocName,
        data: points,
        borderColor: getColor(allocName, a),
        backgroundColor: getColor(allocName, a),
        borderWidth: 2,
        pointRadius: 4,
        pointHoverRadius: 6,
        tension: 0.1,
        fill: false,
      });
    }
    return datasets;
  }

  // Create a Chart.js chart in the given canvas for a metric.
  function createChart(canvas, title, datasets, formatFn) {
    return new Chart(canvas, {
      type: "line",
      data: { datasets: datasets },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        interaction: {
          mode: "nearest",
          axis: "x",
          intersect: false,
        },
        plugins: {
          legend: {
            position: "bottom",
            labels: {
              color: "#c0caf5",
              boxWidth: 12,
              padding: 12,
              font: { size: 11 },
            },
          },
          tooltip: {
            backgroundColor: "#24283b",
            titleColor: "#c0caf5",
            bodyColor: "#c0caf5",
            borderColor: "#3b4261",
            borderWidth: 1,
            callbacks: {
              title: function (items) {
                if (!items.length) return "";
                var d = new Date(items[0].parsed.x);
                return d.toLocaleDateString("en-US", {
                  year: "numeric",
                  month: "short",
                  day: "numeric",
                });
              },
              afterTitle: function (items) {
                if (!items.length) return "";
                var raw = items[0].raw;
                if (raw && raw.sha) {
                  return raw.sha.substring(0, 12);
                }
                return "";
              },
              label: function (item) {
                return item.dataset.label + ": " + formatFn(item.parsed.y);
              },
            },
          },
        },
        scales: {
          x: {
            type: "time",
            time: {
              tooltipFormat: "MMM d, yyyy",
              displayFormats: {
                day: "MMM d",
                week: "MMM d",
                month: "MMM yyyy",
              },
            },
            grid: { color: "#3b4261", drawBorder: false },
            ticks: { color: "#565f89", font: { size: 10 } },
          },
          y: {
            grid: { color: "#3b4261", drawBorder: false },
            ticks: {
              color: "#565f89",
              font: { size: 10 },
              callback: function (value) {
                return formatFn(value);
              },
            },
            beginAtZero: false,
          },
        },
      },
    });
  }

  // Render all charts for a given machine.
  function renderMachine(machineData) {
    var container = document.getElementById("charts-container");
    if (!container) return;
    container.innerHTML = "";

    var benchNames = collectBenchmarkNames(machineData);

    if (benchNames.length === 0) {
      container.innerHTML = '<div class="no-data">No benchmark data available.</div>';
      return;
    }

    for (var i = 0; i < benchNames.length; i++) {
      var name = benchNames[i];
      var section = document.createElement("div");
      section.className = "benchmark-section";

      var heading = document.createElement("h2");
      heading.textContent = name;
      section.appendChild(heading);

      var row = document.createElement("div");
      row.className = "chart-row";

      // Elapsed time chart
      var elapsedCard = document.createElement("div");
      elapsedCard.className = "chart-card";
      var elapsedTitle = document.createElement("h3");
      elapsedTitle.textContent = "Elapsed Time";
      elapsedCard.appendChild(elapsedTitle);
      var elapsedWrap = document.createElement("div");
      elapsedWrap.className = "chart-wrapper";
      var elapsedCanvas = document.createElement("canvas");
      elapsedWrap.appendChild(elapsedCanvas);
      elapsedCard.appendChild(elapsedWrap);
      row.appendChild(elapsedCard);

      // RSS chart
      var rssCard = document.createElement("div");
      rssCard.className = "chart-card";
      var rssTitle = document.createElement("h3");
      rssTitle.textContent = "Peak RSS";
      rssCard.appendChild(rssTitle);
      var rssWrap = document.createElement("div");
      rssWrap.className = "chart-wrapper";
      var rssCanvas = document.createElement("canvas");
      rssWrap.appendChild(rssCanvas);
      rssCard.appendChild(rssWrap);
      row.appendChild(rssCard);

      section.appendChild(row);
      container.appendChild(section);

      var elapsedDS = buildDatasets(machineData, name, "ns/op");
      var rssDS = buildDatasets(machineData, name, "rss-bytes");

      createChart(elapsedCanvas, name + " - Elapsed", elapsedDS, formatNs);
      createChart(rssCanvas, name + " - RSS", rssDS, formatBytes);
    }
  }

  function init() {
    var data = window.benchmarkData;
    if (!data || !data.machines) return;

    var machines = Object.keys(data.machines).sort();
    if (machines.length === 0) return;

    var select = document.getElementById("machine-select");
    if (!select) return;

    for (var i = 0; i < machines.length; i++) {
      var opt = document.createElement("option");
      opt.value = machines[i];
      opt.textContent = machines[i];
      select.appendChild(opt);
    }

    select.addEventListener("change", function () {
      var machineID = select.value;
      if (data.machines[machineID]) {
        renderMachine(data.machines[machineID]);
      }
    });

    renderMachine(data.machines[machines[0]]);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
