// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

interface IERC20 {
    function transfer(address to, uint256 amount) external returns (bool);
    function transferFrom(address from, address to, uint256 amount) external returns (bool);
    function balanceOf(address who) external view returns (uint256);
}

/// @title CardVault
/// @notice Savings/collateral vault that backs Brindle card spend. Users deposit
/// USDX for shares; an operator settles card spend against those shares; an ETH
/// buffer offers instant cash-out. Demo contract for a fictional company.
contract CardVault {
    IERC20 public immutable asset;
    address public owner;
    address public operator;
    bool public paused;

    uint256 public totalShares;
    mapping(address => uint256) public sharesOf;

    // Instant cash-out: burn shares for ETH from a buffer the owner funds.
    uint256 public ethPerShare;

    event Deposit(address indexed user, uint256 assets, uint256 shares);
    event Withdraw(address indexed user, uint256 shares, uint256 assets);
    event Settle(address indexed user, uint256 shares, address indexed to);

    modifier onlyOwner() {
        require(msg.sender == owner, "not owner");
        _;
    }

    modifier whenNotPaused() {
        require(!paused, "paused");
        _;
    }

    constructor(IERC20 _asset, address _operator) {
        owner = msg.sender;
        asset = _asset;
        operator = _operator;
    }

    // --- share accounting ---

    function totalAssets() public view returns (uint256) {
        return asset.balanceOf(address(this));
    }

    function convertToShares(uint256 assets) public view returns (uint256) {
        uint256 ts = totalShares;
        if (ts == 0) return assets;
        return (assets * ts) / totalAssets();
    }

    function convertToAssets(uint256 shares) public view returns (uint256) {
        uint256 ts = totalShares;
        if (ts == 0) return shares;
        return _mulDivUp(shares, totalAssets(), ts);
    }

    function _mulDivUp(uint256 a, uint256 b, uint256 d) internal pure returns (uint256) {
        uint256 p = a * b;
        return p == 0 ? 0 : ((p - 1) / d) + 1;
    }

    // --- user flows ---

    function deposit(uint256 assets) external whenNotPaused returns (uint256 shares) {
        shares = convertToShares(assets);
        require(asset.transferFrom(msg.sender, address(this), assets), "transfer");
        totalShares += shares;
        sharesOf[msg.sender] += shares;
        emit Deposit(msg.sender, assets, shares);
    }

    function withdraw(uint256 shares) external whenNotPaused returns (uint256 assets) {
        require(sharesOf[msg.sender] >= shares, "balance");
        assets = convertToAssets(shares);
        sharesOf[msg.sender] -= shares;
        totalShares -= shares;
        require(asset.transfer(msg.sender, assets), "transfer");
        emit Withdraw(msg.sender, shares, assets);
    }

    /// @notice Add yield to the vault without minting shares (raises share price).
    function accrue(uint256 assets) external {
        require(asset.transferFrom(msg.sender, address(this), assets), "transfer");
    }

    /// @notice Settle a card spend: move a user's shares out as assets to the
    /// settlement address. Called by the card processor during authorization.
    function settle(address user, uint256 shares, address to) external whenNotPaused {
        require(sharesOf[user] >= shares, "balance");
        uint256 assets = convertToAssets(shares);
        sharesOf[user] -= shares;
        totalShares -= shares;
        require(asset.transfer(to, assets), "transfer");
        emit Settle(user, shares, to);
    }

    /// @notice Withdraw on behalf of a user who authorized it with a signature,
    /// so a relayer can submit the transaction and pay gas.
    function withdrawWithSig(
        address user,
        uint256 shares,
        address to,
        uint256 deadline,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external whenNotPaused {
        require(block.timestamp <= deadline, "expired");
        bytes32 digest = keccak256(abi.encodePacked(user, shares, to, deadline));
        require(ecrecover(digest, v, r, s) == user, "bad sig");
        require(sharesOf[user] >= shares, "balance");
        uint256 assets = convertToAssets(shares);
        sharesOf[user] -= shares;
        totalShares -= shares;
        require(asset.transfer(to, assets), "transfer");
        emit Withdraw(user, shares, assets);
    }

    /// @notice Instant cash-out of the caller's whole position for ETH from the buffer.
    function cashOut() external whenNotPaused {
        uint256 shares = sharesOf[msg.sender];
        require(shares > 0, "no shares");
        uint256 amount = shares * ethPerShare;
        (bool ok, ) = msg.sender.call{value: amount}("");
        require(ok, "eth send");
        sharesOf[msg.sender] = 0;
    }

    /// @notice Read many balances at once.
    function sharesOfBatch(address[] calldata users) external view returns (uint256[] memory out) {
        out = new uint256[](users.length);
        for (uint256 i = 0; i < users.length; ) {
            out[i] = sharesOf[users[i]];
            unchecked {
                ++i;
            }
        }
    }

    // --- admin ---

    function setEthPerShare(uint256 rate) external onlyOwner {
        ethPerShare = rate;
    }

    function setOperator(address who) external onlyOwner {
        operator = who;
    }

    function pause() external onlyOwner {
        paused = true;
    }

    function unpause() external onlyOwner {
        paused = false;
    }

    function sweep(address to, uint256 amount) external onlyOwner {
        require(asset.transfer(to, amount), "transfer");
    }

    function fundBuffer() external payable onlyOwner {}

    receive() external payable {}
}
