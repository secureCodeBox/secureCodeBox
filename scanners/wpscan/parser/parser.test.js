// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

import { readFile } from "node:fs/promises";
import { validateParser } from "@securecodebox/parser-sdk-nodejs/parser-utils";

import { parse } from "./parser";

test("WPScan parser parses a successfully scan result with at least one informational finding", async () => {
  const scanResults = await readFile(
    __dirname + "/__testFiles__/example-latest.json",
    {
      encoding: "utf8",
    },
  );

  const findings = await parse(scanResults);
  expect(validateParser(findings)).toBeUndefined();
  expect(findings).toMatchInlineSnapshot(`
    [
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://www.example.com/",
          "ip_addresses": [
            "192.168.200.100",
          ],
          "wp_confirmed_by": {},
          "wp_found_by": "Rss Generator (Passive Detection)",
          "wp_interesting_entries": [
            "https://www.example.com/feed/, <generator>https://wordpress.org/?v=5.3.3</generator>",
            "https://www.example.com/comments/feed/, <generator>https://wordpress.org/?v=5.3.3</generator>",
          ],
          "wp_release_date": "2020-04-29",
          "wp_release_status": "latest",
          "wp_version": "5.3.3",
          "wp_vulnerabilities": [],
          "wpscan_requests": 2335,
          "wpscan_version": "3.8.1",
        },
        "category": "WordPress Service",
        "description": "WordPress Service Information",
        "identified_at": "2020-06-06T21:52:22.000Z",
        "location": "https://www.example.com/",
        "name": "WordPress Service",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://www.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Headers (Passive Detection)",
          "wp_interesting_entries": [
            "Server: Apache/2.4.29 (Ubuntu)",
          ],
        },
        "category": "WordPress headers",
        "description": "Headers",
        "location": "https://www.example.com/",
        "name": "WordPress finding 'headers'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://www.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Robots Txt (Aggressive Detection)",
          "wp_interesting_entries": [
            "/wp-admin/",
            "/wp-admin/admin-ajax.php",
          ],
        },
        "category": "WordPress robots_txt",
        "description": "https://www.example.com/robots.txt",
        "location": "https://www.example.com/robots.txt",
        "name": "WordPress finding 'robots_txt'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://www.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress readme",
        "description": "https://www.example.com/readme.html",
        "location": "https://www.example.com/readme.html",
        "name": "WordPress finding 'readme'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 80,
          "hostname": "https://www.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress mu_plugins",
        "description": "This site has 'Must Use Plugins': https://www.example.com/wp-content/mu-plugins/",
        "location": "https://www.example.com/wp-content/mu-plugins/",
        "name": "WordPress finding 'mu_plugins'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "http://codex.wordpress.org/Must_Use_Plugins",
          },
        ],
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 60,
          "hostname": "https://www.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress wp_cron",
        "description": "The external WP-Cron seems to be enabled: https://www.example.com/wp-cron.php",
        "location": "https://www.example.com/wp-cron.php",
        "name": "WordPress finding 'wp_cron'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "https://www.iplocation.net/defend-wordpress-from-ddos",
          },
          {
            "type": "URL",
            "value": "https://github.com/wpscanteam/wpscan/issues/1299",
          },
        ],
        "severity": "INFORMATIONAL",
      },
    ]
  `);
});

test("WPScan parser parses a scan result file without a detected wp version correctly", async () => {
  const scanResults = await readFile(
    __dirname + "/__testFiles__/no-version-detected.json",
    {
      encoding: "utf8",
    },
  );

  const findings = await parse(scanResults);
  expect(validateParser(findings)).toBeUndefined();
  expect(findings).toMatchInlineSnapshot(`
    [
      {
        "attributes": {
          "confidence": undefined,
          "hostname": "https://wp.example.com/",
          "ip_addresses": [
            "203.0.113.42",
          ],
          "wp_confirmed_by": undefined,
          "wp_found_by": undefined,
          "wp_interesting_entries": undefined,
          "wp_release_date": undefined,
          "wp_release_status": undefined,
          "wp_version": undefined,
          "wp_vulnerabilities": undefined,
          "wpscan_requests": 3734,
          "wpscan_version": "3.8.17",
        },
        "category": "WordPress Service",
        "description": "WordPress Service Information",
        "identified_at": "2021-05-17T14:18:06.000Z",
        "location": "https://wp.example.com/",
        "name": "WordPress Service",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://wp.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Headers (Passive Detection)",
          "wp_interesting_entries": [
            "Server: Apache",
            "Expect-CT: max-age=86400, enforce",
          ],
        },
        "category": "WordPress headers",
        "description": "Headers",
        "location": "https://wp.example.com/",
        "name": "WordPress finding 'headers'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://wp.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Robots Txt (Aggressive Detection)",
          "wp_interesting_entries": [
            "/wp-admin/",
            "/wp-admin/admin-ajax.php",
          ],
        },
        "category": "WordPress robots_txt",
        "description": "robots.txt found: https://wp.example.com/robots.txt",
        "location": "https://wp.example.com/robots.txt",
        "name": "WordPress finding 'robots_txt'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "https://wp.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress readme",
        "description": "WordPress readme found: https://wp.example.com/readme.html",
        "location": "https://wp.example.com/readme.html",
        "name": "WordPress finding 'readme'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 80,
          "hostname": "https://wp.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress mu_plugins",
        "description": "This site has 'Must Use Plugins': https://wp.example.com/wp-content/mu-plugins/",
        "location": "https://wp.example.com/wp-content/mu-plugins/",
        "name": "WordPress finding 'mu_plugins'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "http://codex.wordpress.org/Must_Use_Plugins",
          },
        ],
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 60,
          "hostname": "https://wp.example.com/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress wp_cron",
        "description": "The external WP-Cron seems to be enabled: https://wp.example.com/wp-cron.php",
        "location": "https://wp.example.com/wp-cron.php",
        "name": "WordPress finding 'wp_cron'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "https://www.iplocation.net/defend-wordpress-from-ddos",
          },
          {
            "type": "URL",
            "value": "https://github.com/wpscanteam/wpscan/issues/1299",
          },
        ],
        "severity": "INFORMATIONAL",
      },
    ]
  `);
});

test("should properly parse empty json file", async () => {
  const jsonContent = await readFile(
    __dirname + "/__testFiles__/empty-localhost.json",
    {
      encoding: "utf8",
    },
  );
  const findings = await parse(jsonContent);
  expect(validateParser(findings)).toBeUndefined();
  expect(findings).toMatchInlineSnapshot(`[]`);
});

test("should properly parse a scan result without plugins detection", async () => {
  const jsonContent = await readFile(
    __dirname + "/__testFiles__/old-wordpress-without-plugins.json",
    {
      encoding: "utf8",
    },
  );
  const findings = await parse(jsonContent);
  expect(validateParser(findings)).toBeUndefined();
  expect(findings).toMatchInlineSnapshot(`
    [
      {
        "attributes": {
          "confidence": 100,
          "hostname": "http://old-wordpress.demo-targets.svc/",
          "ip_addresses": [
            "10.96.236.51",
          ],
          "wp_confirmed_by": {
            "Meta Generator (Passive Detection)": {
              "confidence": 60,
              "interesting_entries": [
                "http://old-wordpress.demo-targets.svc/, Match: 'WordPress 4.9.8'",
              ],
            },
          },
          "wp_found_by": "Emoji Settings (Passive Detection)",
          "wp_interesting_entries": [
            "http://old-wordpress.demo-targets.svc/, Match: 'wp-includes\\/js\\/wp-emoji-release.min.js?ver=4.9.8'",
          ],
          "wp_release_date": "2018-08-02",
          "wp_release_status": "insecure",
          "wp_version": "4.9.8",
          "wp_vulnerabilities": [],
          "wpscan_requests": 27,
          "wpscan_version": "4.0.0",
        },
        "category": "WordPress Service",
        "description": "WordPress Service Information",
        "identified_at": "2026-06-12T15:18:15.000Z",
        "location": "http://old-wordpress.demo-targets.svc/",
        "name": "WordPress Service",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "http://old-wordpress.demo-targets.svc/",
          "wp_confirmed_by": {},
          "wp_found_by": "Headers (Passive Detection)",
          "wp_interesting_entries": [
            "Server: Apache/2.4.25 (Debian)",
            "X-Powered-By: PHP/7.2.12",
          ],
        },
        "category": "WordPress headers",
        "description": "Headers",
        "location": "http://old-wordpress.demo-targets.svc/",
        "name": "WordPress finding 'headers'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "http://old-wordpress.demo-targets.svc/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress xmlrpc",
        "description": "XML-RPC seems to be enabled: http://old-wordpress.demo-targets.svc/xmlrpc.php",
        "location": "http://old-wordpress.demo-targets.svc/xmlrpc.php",
        "name": "WordPress finding 'xmlrpc'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "http://codex.wordpress.org/XML-RPC_Pingback_API",
          },
          {
            "type": "METASPLOIT",
            "value": "auxiliary/scanner/http/wordpress_ghost_scanner",
          },
          {
            "type": "METASPLOIT",
            "value": "auxiliary/dos/http/wordpress_xmlrpc_dos",
          },
          {
            "type": "METASPLOIT",
            "value": "auxiliary/scanner/http/wordpress_xmlrpc_login",
          },
          {
            "type": "METASPLOIT",
            "value": "auxiliary/scanner/http/wordpress_pingback_access",
          },
        ],
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 100,
          "hostname": "http://old-wordpress.demo-targets.svc/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress readme",
        "description": "WordPress readme found: http://old-wordpress.demo-targets.svc/readme.html",
        "location": "http://old-wordpress.demo-targets.svc/readme.html",
        "name": "WordPress finding 'readme'",
        "osi_layer": "APPLICATION",
        "references": null,
        "severity": "INFORMATIONAL",
      },
      {
        "attributes": {
          "confidence": 60,
          "hostname": "http://old-wordpress.demo-targets.svc/",
          "wp_confirmed_by": {},
          "wp_found_by": "Direct Access (Aggressive Detection)",
          "wp_interesting_entries": [],
        },
        "category": "WordPress wp_cron",
        "description": "The external WP-Cron seems to be enabled: http://old-wordpress.demo-targets.svc/wp-cron.php",
        "location": "http://old-wordpress.demo-targets.svc/wp-cron.php",
        "name": "WordPress finding 'wp_cron'",
        "osi_layer": "APPLICATION",
        "references": [
          {
            "type": "URL",
            "value": "https://www.iplocation.net/defend-wordpress-from-ddos",
          },
          {
            "type": "URL",
            "value": "https://github.com/wpscanteam/wpscan/issues/1299",
          },
        ],
        "severity": "INFORMATIONAL",
      },
    ]
  `);
});