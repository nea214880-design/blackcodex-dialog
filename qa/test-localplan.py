#!/usr/bin/env python3
"""Offline tests of the exact 0.8 allocation rules, not a Docker runtime test."""
import ipaddress as ip, unittest, sys
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'deploy'))
# Allows running from split patch and qa staging during review.
if not Path(sys.path[0]).exists(): sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'patch'/'deploy'))
from localplan import choose,parse_pair,route_networks,linux_forwarding_context,windows_forwarding_context
class Networks(unittest.TestCase):
 def test_free_pair(self):
  a,b=choose([]); self.assertEqual(str(a),'10.214.241.0/28'); self.assertEqual(str(b),'10.214.241.16/28')
 def test_existing_docker_and_windows_vpn(self):
  a,b=choose([ip.ip_network('10.0.0.0/8'),ip.ip_network('172.30.247.0/27')]); self.assertEqual(str(a),'172.30.247.32/28'); self.assertFalse(a.overlaps(b))
 def test_split_vpn_fails_closed(self):
  with self.assertRaises(ValueError): choose([ip.ip_network('0.0.0.0/1'),ip.ip_network('128.0.0.0/1')])
 def test_existing_default_pools_exhausted(self):
  a,b=choose(list(map(ip.ip_network,['172.16.0.0/12','192.168.0.0/16','10.214.240.0/24']))); self.assertEqual((str(a),str(b)),('10.214.241.0/28','10.214.241.16/28'))
 def test_complete_windows_split_default_not_specific_routes(self):
  ctx=dict(InterfaceIndex=22,NextHop='198.18.0.1',RouteMetric=0,Protocol=3,CompartmentId=1)
  routes=[dict(ctx,DestinationPrefix=n) for n in ['0.0.0.0/1','128.0.0.0/1','198.18.0.0/16','10.214.241.0/27']]
  used=route_networks(routes,windows_forwarding_context)
  self.assertEqual(list(map(str,used)),['198.18.0.0/16','10.214.241.0/27'])
  self.assertEqual(list(map(str,choose(used))),['10.214.241.32/28','10.214.241.48/28'])
 def test_lone_mismatched_and_duplicate_windows_split_still_block(self):
  a=dict(DestinationPrefix='0.0.0.0/1',InterfaceIndex=22,NextHop='198.18.0.1',RouteMetric=0,Protocol=3,CompartmentId=1)
  b=dict(a,DestinationPrefix='128.0.0.0/1')
  bad=[[a],[a,dict(b,InterfaceIndex=25)],[a,dict(b,NextHop='192.0.2.1')],[a,dict(b,RouteMetric=9)],[a,dict(b,Protocol=4)],[a,dict(b,CompartmentId=2)],[a,b,b],[{'DestinationPrefix':a['DestinationPrefix']},{'DestinationPrefix':b['DestinationPrefix']}]]
  for rows in bad:
   with self.subTest(rows=rows), self.assertRaises(ValueError):
    choose(route_networks(rows,windows_forwarding_context)+[ip.ip_network('172.16.0.0/12'),ip.ip_network('192.168.0.0/16')])
  # A separate /1 remains present; it only blocks the half it covers.
  used=route_networks([a,b,dict(b,InterfaceIndex=25)],windows_forwarding_context)
  self.assertEqual(list(map(str,used)),['128.0.0.0/1'])
  self.assertTrue(all(not n.overlaps(used[0]) for n in choose(used)))
 def test_linux_context_never_combines_tables_or_sources(self):
  a=dict(dst='0.0.0.0/1',dev='tun0',gateway='198.18.0.1',metric=10,table=100,protocol='static')
  b=dict(a,dst='128.0.0.0/1')
  self.assertEqual(route_networks([a,b],linux_forwarding_context),[])
  self.assertEqual(len(route_networks([a,dict(b,table=200)],linux_forwarding_context)),2)
  self.assertEqual(len(route_networks([a,dict(b,type='blackhole')],linux_forwarding_context)),2)
  self.assertEqual(len(route_networks([a,dict(b,nhid=42)],linux_forwarding_context)),2)
 def test_docker_ipam_is_never_normalized(self):
  with self.assertRaises(ValueError): choose([ip.ip_network('0.0.0.0/1'),ip.ip_network('128.0.0.0/1')])
 def test_expanded_private_space_and_complete_exhaustion(self):
  a,b=choose(list(map(ip.ip_network,['10.214.240.0/22','172.16.0.0/12','192.168.0.0/16'])))
  self.assertEqual((str(a),str(b)),('10.0.0.0/28','10.0.0.16/28'))
  with self.assertRaises(ValueError):choose(list(map(ip.ip_network,['10.0.0.0/8','172.16.0.0/12','192.168.0.0/16'])))
 def test_sub_28_route_reserves_whole_candidate(self):
  a,b=choose([ip.ip_network('10.214.241.7/32')]); self.assertEqual(str(a),'10.214.241.16/28'); self.assertEqual(str(b),'10.214.241.32/28')
 def test_invalid_pairs(self):
  for a,b in [('10.0.0.1/28','10.0.0.16/28'),('10.0.0.0/28','10.0.0.0/28'),('100.64.0.0/28','10.0.1.0/28'),('172.0.0.0/28','10.0.1.0/28'),('::/28','10.0.0.0/28'),('10.0.0.0/24','10.0.1.0/28')]:
   with self.subTest(a=a,b=b),self.assertRaises(ValueError):parse_pair(a,b)
 def test_valid(self):
  self.assertEqual([str(n) for n in parse_pair('172.28.7.0/28','192.168.33.0/28')],['172.28.7.0/28','192.168.33.0/28'])
if __name__=='__main__':unittest.main()
