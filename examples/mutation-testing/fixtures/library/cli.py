"""The library's command line: python3 cli.py fee DAYS, or python3 cli.py due MEMBER."""
import json
import sys

from fees import late_fee
from loans import loan_days

if sys.argv[1] == "fee":
    print(json.dumps({"fee_cents": late_fee(int(sys.argv[2]))}))
else:
    print(json.dumps({"loan_days": loan_days(sys.argv[2])}))
