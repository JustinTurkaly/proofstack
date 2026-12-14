#!/bin/sh
# price PRICE DISCOUNT: the price after a discount. The PR under review
# meant to subtract the discount, but adds it.
echo "total: $(($1 + $2))"
