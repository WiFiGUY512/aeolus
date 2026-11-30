# 0403. The speed server's name, from the AP's own DNS where the network's does not know it

- Status: Accepted (Griff, 2026-11-21: "fix the small things found today")
- Date: 2026-11-21
- Proposed by: Claude, from the client tests of a day of speed tests
- Refines: 0244 (a speed server the network cannot find fails no test), 0134 (speed measured)

## Context

- **A client test looks the speed server's name up as a client would,** of the DNS server the network's DHCP names, and a name that server does not know leaves the speed unmeasured (0244). The test passes all the same.
- **A site's own name is not in a public DNS.** The lab's two tunnelled networks are given a public DNS, and their tests said "no speed: its name was not found" each time. Their radios' speeds were measured only by the other networks' turns.
- **The speed is the radio's.** The name is only the way to the server.

## Decision

- **Where the network's DNS has no address for the speed server's name, the AP asks its own DNS,** its uplink's servers as netifd names them, from the AP itself and not through the network under test.
- **Where that gives an address, the speed is measured by it,** from the test's client as before, and the test's steps say so: that the network's DNS has no address for the name, and what the AP's own gives.
- **The server then has two seconds to take a connection,** not five: a network kept from the site's servers on purpose, as a guest network is, costs a test two seconds, and says it could not reach it.
- **A speed left unmeasured still fails no test** (0244), whichever way.

## Consequences

- **The remote speed server's name** (0134) is looked up of the network's DNS alone, as before: it is a public name, and a network that cannot find it has something to say.
- **A network whose own DNS does not know the server and that cannot reach it** says, each test, that the server did not answer in two seconds, where it said its name was not found.
- **More speeds are measured:** each takes a radio's air for about twelve seconds, as every speed measured does.

## Checked

- **The AP's own DNS servers,** with the real ucode: the IPv4 ones a resolv.conf names, in its order, each once and four at most; not the AP itself, an IPv6 one, or what is no address; lines that end as DOS's do read as any.
- **After the release (v0.370.0),** a test of a tunnelled network asked by hand on a C-460: its steps said the network's DNS has no address for the speed server and that the AP's own DNS gives one; the server then did not answer within two seconds, and the test passed with no speed. The lab's tunnelled networks are kept from its speed server, which the name not being found had hidden: only a remote speed server can measure them.
