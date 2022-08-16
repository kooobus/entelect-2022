#! /usr/bin/env python3

import json
import sys
import os
from tqdm import tqdm

log = sys.argv[1]
step = 1 if len(sys.argv) <= 2 else int(sys.argv[2])

print('cleaning', log, 'with a step of', step)

delete = set([
    'PopulationTiers',

    'World/Map/ScoutTowers/Nodes',
    'World/Map/ScoutTowers/Territory',
    'World/Map/ScoutTowers/Id',

    'World/Map/Nodes/TerritoryBase',
    'World/Map/Nodes/Ticks',
    'World/Map/Nodes/CurrentRegenTick',
    'World/Map/Nodes/RegenerationRate',
    'World/Map/Nodes/RegenerationRate',
    'World/Map/Nodes/MaxResourceAmount',
    'World/Map/Nodes/Reward',
    'World/Map/Nodes/MaxUnits',
    'World/Map/Territory',

    'Bots/CurrentTierLevel',
    'Bots/Position',
    'Bots/Buildings/Territory',
    'Bots/Buildings/StatusMultiplier',
    'Bots/Map/AvailableNodes',
    'Bots/Map/ScoutTowers',
])

with open(log, 'r') as f:
    data = json.load(f)

path = []

def check(d, path=[]):
    if type(d) is list:
        itr = tqdm(d) if path == [] else d

        for item in itr:
            check(item, path)
    elif type(d) is dict:
        to_delete = []
        for key in d:
            p = path + [key]

            if '/'.join(p) in delete:
                to_delete.append(key)
            elif type(d[key]) in [dict, list]:
                check(d[key], path=p)

        for key in to_delete:
            del d[key]

check(data[::step])

dirname = os.path.dirname(log)
fname, ext = os.path.splitext(os.path.basename(log))

new_path = f'{dirname}/{fname}_clean{ext}'

with open(new_path, 'w') as f:
    json.dump(data[::step], f)
