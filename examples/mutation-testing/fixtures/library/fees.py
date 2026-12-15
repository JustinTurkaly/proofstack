# Late fees for a made-up library, in cents.


def late_fee(days_late):
    if days_late < 1:
        return 0
    return days_late * 25
