import React, { useEffect, useState } from 'react';
import {
  Box,
  SimpleGrid,
  Stat,
  StatLabel,
  StatNumber,
  StatHelpText,
  Text,
  Table,
  Thead,
  Tbody,
  Tr,
  Th,
  Td,
  Button,
  Flex,
  Icon,
  Spinner,
  useColorModeValue,
} from '@chakra-ui/react';
import { useNavigate } from 'react-router-dom';
import { MdHome, MdPeople, MdAttachMoney, MdWarning, MdInfoOutline } from 'react-icons/md';
import Card from 'components/card/Card';
import { formatBillType, formatCurrency } from 'utils/formatters';

const API_BASE_URL = process.env.REACT_APP_API_BASE_URL;

const AdminHomePage = () => {
  const navigate = useNavigate();
  const textColor = useColorModeValue('secondaryGray.900', 'white');
  const subtleColor = useColorModeValue('gray.500', 'gray.400');
  const borderColor = useColorModeValue('gray.200', 'whiteAlpha.100');

  const [overview, setOverview] = useState(null);
  const [revenue, setRevenue] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const loadReports = async () => {
      setLoading(true);
      setError('');
      try {
        const token = localStorage.getItem('token');
        if (!token) {
          throw new Error('Không tìm thấy phiên đăng nhập');
        }
        const headers = { Authorization: `Bearer ${token}` };
        const [ovRes, revRes] = await Promise.all([
          fetch(`${API_BASE_URL}/api/reports/overview`, { headers }),
          fetch(`${API_BASE_URL}/api/reports/revenue`, { headers }),
        ]);
        if (!ovRes.ok || !revRes.ok) {
          throw new Error('Không thể tải dữ liệu báo cáo tổng quan');
        }
        const [ovData, revData] = await Promise.all([ovRes.json(), revRes.json()]);
        if (active) {
          setOverview(ovData);
          setRevenue(revData);
        }
      } catch (err) {
        if (active) {
          setError(err.message || 'Lỗi tải báo cáo');
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    };
    loadReports();
    return () => {
      active = false;
    };
  }, []);

  return (
    <Box pt={{ base: '130px', md: '80px', xl: '80px' }} pb={8}>
      <Flex justify="space-between" align="center" wrap="wrap" gap={3} mb={6}>
        <Box>
          <Text fontSize="2xl" fontWeight="700" color={textColor}>
            Tổng quan quản trị
          </Text>
          <Text fontSize="sm" color={subtleColor}>
            Số liệu thời gian thực từ các dịch vụ Identity, Property và Billing
          </Text>
        </Box>
        <Flex gap={2} wrap="wrap">
          <Button size="sm" colorScheme="brand" onClick={() => navigate('/admin/apartment')}>
            Quản lý căn hộ
          </Button>
          <Button size="sm" colorScheme="blue" variant="outline" onClick={() => navigate('/admin/resident')}>
            Quản lý cư dân
          </Button>
          <Button size="sm" colorScheme="green" variant="outline" onClick={() => navigate('/admin/bill')}>
            Quản lý hóa đơn
          </Button>
        </Flex>
      </Flex>

      {loading ? (
        <Flex justify="center" align="center" minH="220px">
          <Spinner size="lg" color="brand.500" />
        </Flex>
      ) : error ? (
        <Card mb={6}>
          <Text color="red.500" fontWeight="600">{error}</Text>
        </Card>
      ) : (
        <>
          <SimpleGrid columns={{ base: 1, md: 2, xl: 4 }} spacing="20px" mb="20px">
            <Card>
              <Flex align="center" gap={3}>
                <Icon as={MdHome} w={8} h={8} color="blue.500" />
                <Stat>
                  <StatLabel color={subtleColor}>Căn hộ</StatLabel>
                  <StatNumber color={textColor}>{overview?.apartments?.total ?? 0}</StatNumber>
                  <StatHelpText mb={0}>
                    Đang ở: {overview?.apartments?.occupied ?? 0} · Trống: {overview?.apartments?.vacant ?? 0} ({overview?.apartments?.occupancyRate ?? 0}%)
                  </StatHelpText>
                </Stat>
              </Flex>
            </Card>

            <Card>
              <Flex align="center" gap={3}>
                <Icon as={MdPeople} w={8} h={8} color="purple.500" />
                <Stat>
                  <StatLabel color={subtleColor}>Tài khoản & Cư dân</StatLabel>
                  <StatNumber color={textColor}>{overview?.users?.total ?? 0}</StatNumber>
                  <StatHelpText mb={0}>
                    Cư dân: {overview?.users?.residents ?? 0} · Hoạt động: {overview?.users?.active ?? 0}
                  </StatHelpText>
                </Stat>
              </Flex>
            </Card>

            <Card>
              <Flex align="center" gap={3}>
                <Icon as={MdAttachMoney} w={8} h={8} color="green.500" />
                <Stat>
                  <StatLabel color={subtleColor}>Đã thu</StatLabel>
                  <StatNumber color="green.500" fontSize="xl">
                    {formatCurrency(overview?.billing?.paidAmount ?? 0)}
                  </StatNumber>
                  <StatHelpText mb={0}>
                    {overview?.billing?.paidBills ?? 0} / {overview?.billing?.totalBills ?? 0} hóa đơn
                  </StatHelpText>
                </Stat>
              </Flex>
            </Card>

            <Card>
              <Flex align="center" gap={3}>
                <Icon as={MdWarning} w={8} h={8} color="orange.500" />
                <Stat>
                  <StatLabel color={subtleColor}>Chưa thanh toán</StatLabel>
                  <StatNumber color="orange.500" fontSize="xl">
                    {formatCurrency(overview?.billing?.unpaidAmount ?? 0)}
                  </StatNumber>
                  <StatHelpText mb={0}>
                    Quá hạn: {overview?.billing?.overdueBills ?? 0} ({formatCurrency(overview?.billing?.overdueAmount ?? 0)})
                  </StatHelpText>
                </Stat>
              </Flex>
            </Card>
          </SimpleGrid>

          <Card mb="20px" overflowX="auto">
            <Text fontSize="lg" fontWeight="700" color={textColor} mb={4}>
              Phân tích doanh thu theo loại hóa đơn
            </Text>
            <Table variant="simple" size="sm">
              <Thead>
                <Tr>
                  <Th borderColor={borderColor}>Loại hóa đơn</Th>
                  <Th borderColor={borderColor} isNumeric>Tổng số</Th>
                  <Th borderColor={borderColor} isNumeric>Đã thanh toán</Th>
                  <Th borderColor={borderColor} isNumeric>Chưa thanh toán</Th>
                  <Th borderColor={borderColor} isNumeric>Tổng tiền</Th>
                </Tr>
              </Thead>
              <Tbody>
                {(revenue?.byType || []).length === 0 ? (
                  <Tr>
                    <Td colSpan={5} textAlign="center" color={subtleColor}>
                      Chưa có dữ liệu hóa đơn
                    </Td>
                  </Tr>
                ) : (
                  revenue.byType.map((item) => (
                    <Tr key={item.billType}>
                      <Td fontWeight="600" color={textColor}>{formatBillType(item.billType)}</Td>
                      <Td isNumeric>{item.totalBills}</Td>
                      <Td isNumeric color="green.500" fontWeight="600">{formatCurrency(item.paidAmount)}</Td>
                      <Td isNumeric color="orange.500" fontWeight="600">{formatCurrency(item.unpaidAmount)}</Td>
                      <Td isNumeric fontWeight="700" color={textColor}>{formatCurrency(item.totalAmount)}</Td>
                    </Tr>
                  ))
                )}
              </Tbody>
            </Table>
          </Card>
        </>
      )}

      <Card>
        <Flex align="center" gap={2} mb={2}>
          <Icon as={MdInfoOutline} color="blue.500" w={5} h={5} />
          <Text fontWeight="700" color={textColor}>Thông tin chung cư BlueMoon</Text>
        </Flex>
        <Text fontSize="sm" color={subtleColor}>
          Địa chỉ: Số 1, đường Đại Cồ Việt, Hai Bà Trưng, Hà Nội, Việt Nam · Hệ thống quản lý nhà trọ trên kiến trúc microservices (Gateway, Identity, Property, Billing, Notification, BFF, Reporting).
        </Text>
      </Card>
    </Box>
  );
};

export default AdminHomePage;
