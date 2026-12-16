// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {MockUSDX} from "../src/MockUSDX.sol";
import {CardVault, IERC20} from "../src/CardVault.sol";

contract CardVaultTest is Test {
    MockUSDX token;
    CardVault vault;
    address owner = address(this);
    address operator = address(0xA11CE);
    address alice = address(0xA1);
    address bob = address(0xB0);

    function setUp() public {
        token = new MockUSDX();
        vault = new CardVault(IERC20(address(token)), operator);
        token.mint(alice, 1_000_000);
        token.mint(bob, 1_000_000);
    }

    function _deposit(address who, uint256 amount) internal returns (uint256) {
        vm.startPrank(who);
        token.approve(address(vault), amount);
        uint256 shares = vault.deposit(amount);
        vm.stopPrank();
        return shares;
    }

    function testDepositMintsSharesOneToOne() public {
        uint256 shares = _deposit(alice, 100_000);
        assertEq(shares, 100_000);
        assertEq(vault.sharesOf(alice), 100_000);
        assertEq(vault.totalAssets(), 100_000);
    }

    function testWithdrawReturnsAssets() public {
        _deposit(alice, 100_000);
        vm.prank(alice);
        uint256 assets = vault.withdraw(40_000);
        assertEq(assets, 40_000);
        assertEq(vault.sharesOf(alice), 60_000);
        assertEq(token.balanceOf(alice), 1_000_000 - 100_000 + 40_000);
    }

    function testOperatorCanSettleCardSpend() public {
        _deposit(alice, 100_000);
        address merchant = address(0x1234);
        vm.prank(operator);
        vault.settle(alice, 25_000, merchant);
        assertEq(vault.sharesOf(alice), 75_000);
        assertEq(token.balanceOf(merchant), 25_000);
    }

    function testPauseBlocksDeposits() public {
        vault.pause();
        vm.startPrank(alice);
        token.approve(address(vault), 10_000);
        vm.expectRevert(bytes("paused"));
        vault.deposit(10_000);
        vm.stopPrank();
    }

    function testOnlyOwnerCanSweep() public {
        _deposit(alice, 100_000);
        vm.prank(bob);
        vm.expectRevert(bytes("not owner"));
        vault.sweep(bob, 1);
    }
}
